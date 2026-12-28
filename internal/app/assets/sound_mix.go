package assets

import (
	"context"
	"encoding/binary"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/audio"
	"woody/internal/workflow"
)

// SoundSession is owned by a workbench, under its model lock. The cancel
// hook also stops a native output when mobile goes to sleep between paints.
type SoundSession struct{ cancel context.CancelFunc }

func (s *SoundSession) Stop() {
	if s != nil && s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

type SoundSource struct {
	Key  string // includes the current grant and digest, never a filesystem path
	Load func(context.Context, workflow.AudioWindow) ([]byte, error)
}

const mixRate = workflow.PreviewRate

type laneKey struct {
	source                     string
	offset, end, in, out, gain int
}
type soundLane struct {
	laneKey
	read func(context.Context, workflow.AudioWindow) ([]byte, error)
}

func hasAudio(clips []TimelineClip) bool {
	for _, clip := range clips {
		tr := clip.Trim.Track
		if tr.Gain > 0 || tr.Voice.ID != "" && tr.Voice.Gain > 0 {
			return true
		}
	}
	return false
}
func soundPlan(clips []TimelineClip, preview *TimelinePreview, total int) []soundLane {
	var lanes []soundLane
	equal := slices.ContainsFunc(clips, func(c TimelineClip) bool { return c.Trim.Track.Width == 0 && c.span() == 0 })
	elapsed := 0
	for _, clip := range clips {
		tr := clip.Trim.Track
		span := int(math.Round(float64(clip.span()) * mixRate))
		if equal {
			span = 3 * mixRate
		} else if span <= 0 {
			span = total
		}
		start := elapsed
		if tr.Width == 0 {
			elapsed += span
		} else {
			start = total * tr.Start / 100
		}
		add := func(voice string, offset, end, in, out, gain int) {
			if gain <= 0 || offset >= end {
				return
			}
			var src SoundSource
			if preview.Sound != nil {
				src = preview.Sound(clip.ID, voice)
			}
			lanes = append(lanes, soundLane{laneKey{src.Key, offset, end, in, out, gain}, src.Load})
		}
		add("", start, min(total, start+span), clip.Trim.Head, clip.Trim.Tail, tr.Gain)
		if v := tr.Voice; v.ID != "" {
			add(v.ID, total*v.Start/100, total, v.In*10, v.Out*10, v.Gain)
		}
	}
	return lanes
}

type soundBlock struct {
	start   int
	samples []float32
	partial bool
}

func (b soundBlock) end() int          { return b.start + len(b.samples) }
func (b soundBlock) covers(i int) bool { return i >= b.start && i < b.end() }

// Fetch only overlaps. Each temporary slice is at most 20s of 24k mono
// PCM. No raw video, shared WAV or mixed samples go to a model or to disk.
func mixSound(ctx context.Context, lanes []soundLane, start, total int) soundBlock {
	b := soundBlock{start: start, samples: make([]float32, min(workflow.PreviewSamples, total-start))}
	for _, l := range lanes {
		if ctx.Err() != nil {
			b.partial = true
			break
		}
		lo, hi := max(l.offset, start), min(b.end(), l.end)
		if hi <= lo {
			continue
		}
		window := workflow.AudioWindow{In: l.in, Out: l.out, Offset: lo - l.offset, Length: hi - lo}
		if l.source == "" || l.read == nil || !window.Valid() {
			b.partial = true
			continue
		}
		data, err := l.read(ctx, window)
		if err != nil || !window.ValidPacket(data) {
			b.partial = true
			continue
		}
		gain := float32(l.gain) / (32768 * 100)
		for i := 4; i < len(data); i += 2 {
			b.samples[lo-start+(i-4)/2] += float32(int16(binary.LittleEndian.Uint16(data[i:]))) * gain
		}
	}
	for i, s := range b.samples {
		b.samples[i] = min(float32(.95), max(float32(-.95), s))
	}
	return b
}

type soundMix struct {
	muted        bool
	ctx          context.Context
	cancel       context.CancelFunc
	keys         []laneKey
	total        int
	active, next soundBlock
	pending      chan soundBlock
	pendingStart int
	stopRead     context.CancelFunc
	output       *audio.Player
	detach       func() bool
	stream       *mixStream
	stopStream   context.CancelFunc
	settle       time.Time
}

func (s *soundMix) pause() {
	if s.output != nil {
		s.detach()
		s.stopStream()
		s.stream = nil
		s.output.Close()
		s.output = nil
	}
}
func (s *soundMix) reset() {
	s.pause()
	if s.cancel != nil {
		s.cancel()
	}
	*s = soundMix{muted: s.muted}
}
func (s *soundMix) read(lanes []soundLane, start int) {
	ctx, cancel := context.WithTimeout(s.ctx, 18*time.Second)
	result := make(chan soundBlock, 1)
	total := s.total
	s.pending, s.pendingStart, s.stopRead = result, start, cancel
	go func() {
		defer cancel()
		result <- mixSound(ctx, lanes, start, total)
	}()
}

// prepare runs on the UI thread. Revalidate before using even cached sound.
// Closing a session drops both windows, the queued load and the audio clock.
func (s *soundMix) prepare(preview *TimelinePreview, clips []TimelineClip, frame cutFrame, pos float64, visible, playing, videoReady bool) bool {
	if !visible || !hasAudio(clips) || s.muted {
		s.reset()
		return false
	}
	total := int(math.Round(frame.seconds * mixRate))
	if total <= 0 {
		s.reset()
		return false
	}
	lanes := soundPlan(clips, preview, total)
	if len(lanes) == 0 {
		s.reset()
		return false
	}
	if s.ctx == nil || s.ctx.Err() != nil || s.total != total || !slices.EqualFunc(s.keys, lanes, func(k laneKey, l soundLane) bool { return k == l.laneKey }) {
		edited := s.ctx != nil
		s.reset()
		if edited {
			s.settle = time.Now().Add(145 * time.Millisecond)
		}
		s.total = total
		for _, l := range lanes {
			s.keys = append(s.keys, l.laneKey)
		}
		s.ctx, s.cancel = context.WithCancel(context.Background())
		if preview.Session != nil {
			preview.Session.Stop()
			preview.Session.cancel = s.cancel
		}
	}
	if !playing || !videoReady {
		s.pause()
	}
	// Don't spin up FFmpeg or network requests on each slider tick.
	if !s.settle.IsZero() {
		if time.Now().Before(s.settle) {
			return true
		}
		s.settle = time.Time{}
	}
	i := min(total-1, max(0, int(math.Round(pos*float64(total)))))
	if s.pending != nil {
		select {
		case b := <-s.pending:
			s.pending = nil
			if b.covers(i) {
				s.pause()
				s.active = b
			} else {
				s.next = b
				if s.stream != nil && b.start == s.active.end() {
					select {
					case s.stream.next <- b:
					default:
					}
				}
			}
		default:
		}
	}
	if !s.active.covers(i) {
		if s.next.covers(i) {
			s.active, s.next = s.next, soundBlock{}
		} else {
			s.pause()
			start := i / workflow.PreviewSamples * workflow.PreviewSamples
			if s.pending != nil && s.pendingStart != start {
				s.stopRead()
				s.pending = nil
			}
			if s.pending == nil && videoReady {
				s.read(lanes, start)
			}
			return true
		}
	}
	if playing && videoReady && s.active.end() < total && s.active.end()-i < 4*mixRate && s.pending == nil && !s.next.covers(s.active.end()) {
		s.read(lanes, s.active.end())
	}
	if playing && videoReady && s.output == nil {
		var ctx context.Context
		ctx, s.stopStream = context.WithCancel(s.ctx)
		s.stream = &mixStream{ctx: ctx, next: make(chan soundBlock, 1), current: s.active, start: i, total: total, index: i}
		if s.next.covers(s.active.end()) {
			s.stream.next <- s.next
		}
		s.output = audio.NewPlayer(s.stream)
		s.detach = context.AfterFunc(s.ctx, s.output.Close)
		s.output.Play()
	}
	return true
}
func (s *soundMix) position(last float64) float64 {
	if s.output == nil {
		return last
	}
	at := s.stream.start + int(math.Round(s.output.Position().Seconds()*mixRate))
	if !s.output.Playing() {
		at = s.total
	}
	return min(1, max(last, float64(at)/float64(s.total)))
}

package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// Track belongs to a video source, not a list position. A zero value keeps
// the original silent cut. The primary track defines the render duration.
// A nonzero inset width places this clip on an independent picture layer.
type Track struct {
	Transition           Transition `json:",omitzero"`
	Motion               Motion     `json:",omitzero"`
	Width, Corner, Start int        `json:",omitempty"` // percent of frame, corner 0..3, percent of cut
	Gain                 int        `json:",omitempty"` // level of the clip's own audio, 0..100
	Voice                Voice      `json:",omitzero"`
}

// Voice is one independently placed WAV lane per clip. Only an opaque,
// revocable shared-album identity crosses the wire, never a file path.
type Voice struct {
	ID                   string
	Gain, Start, In, Out int // percentages, Out is the portion trimmed from the tail
}

func (t Track) Valid() bool {
	v := t.Voice
	return t.Transition.valid(t.Width) && t.Motion.valid(t.Width) && t.Gain >= 0 && t.Gain <= 100 && (t.Width == 0 && t.Corner == 0 && t.Start == 0 ||
		t.Width >= 15 && t.Width <= 100 && t.Corner >= 0 && t.Corner <= 3 && t.Start >= 0 && t.Start < 100) &&
		(v == (Voice{}) || canvasFrameID.MatchString(v.ID) && v.Gain >= 0 && v.Gain <= 100 && v.Start >= 0 && v.Start < 100 && v.In >= 0 && v.In < 100 && v.Out >= 0 && v.Out < 100-v.In)
}

func (t Track) Summary() string {
	var s string
	if tr := t.Transition; tr.Style != "" {
		s = fmt.Sprintf(" · %s %.1f s", tr.Style, float64(tr.Tenths)/10)
	}
	if t.Width > 0 {
		s = fmt.Sprintf(" · PIP %d%% %s @ %d%%", t.Width, []string{"↖", "↗", "↙", "↘"}[min(3, max(0, t.Corner))], t.Start)
	}
	if t.Motion.Enabled {
		s = fmt.Sprintf(" · PIP %d%% @ %d%% · %s", t.Width, t.Start, t.Motion.summary())
	}
	if t.Gain > 0 {
		s += fmt.Sprintf(" · VOL %d%%", t.Gain)
	}
	if v := t.Voice; v.ID != "" {
		s += fmt.Sprintf(" · WAV %.4s %d%% @ %d%% (%d–%d%%)", v.ID, v.Gain, v.Start, v.In, 100-v.Out)
	}
	return s
}

var ErrAudioTrack = errors.New("missing or invalid audio track")

type audioKey struct{}
type audioResolver func(string) (string, string)

// WithAudio resolves only WAV grants still published on the executing host.
// The resolver is never serialized into an agent draft or a run journal.
func WithAudio(ctx context.Context, resolve func(id string) (name, digest string)) context.Context {
	return context.WithValue(ctx, audioKey{}, audioResolver(resolve))
}
func readVoice(ctx context.Context, dir *os.Root, id string) ([]byte, error) {
	resolve, _ := ctx.Value(audioKey{}).(audioResolver)
	if resolve == nil || !canvasFrameID.MatchString(id) {
		return nil, ErrAudioTrack
	}
	name, hash := resolve(id)
	mime, b, err := Input(dir, name)
	if err != nil || mime != "audio/wav" || digest(b) != hash {
		return nil, ErrAudioTrack
	}
	return b, nil
}

// AudioReady checks only lanes used by the target cut. A missing voice on
// an unrelated clip must not prevent a partial video render.
func (r Routine) AudioReady(ok func(id string) bool) bool {
	for i, s := range r.Steps {
		if s.Tool != "join" || s.Output != "" {
			continue
		}
		for _, src := range s.Inputs {
			if src < 0 || src >= i {
				return false
			}
			if id := r.Steps[src].Trim.Track.Voice.ID; id != "" && !ok(id) {
				return false
			}
		}
	}
	return true
}

func (r Routine) checkAudio(ctx context.Context, dir *os.Root) bool {
	return r.AudioReady(func(id string) bool { _, err := readVoice(ctx, dir, id); return err == nil })
}

func mergeTrim(b, l, r Trim, bad *bool) Trim {
	tb, tl, tr := b.Track, l.Track, r.Track
	b.Track, l.Track, r.Track = Track{}, Track{}, Track{}
	out := resolveValue(b, l, r, bad)
	voice := resolveValue(tb.Voice, tl.Voice, tr.Voice, bad)
	gain := resolveValue(tb.Gain, tl.Gain, tr.Gain, bad)
	tb.Voice, tl.Voice, tr.Voice = Voice{}, Voice{}, Voice{}
	tb.Gain, tl.Gain, tr.Gain = 0, 0, 0
	if tb.Transition.Style != "" && tl.Transition.Style != "" && tr.Transition.Style != "" {
		// Adjusting duration on one device need not conflict with picking a
		// different effect on another. A concurrent reset remains atomic.
		out.Track.Transition.Style = resolveValue(tb.Transition.Style, tl.Transition.Style, tr.Transition.Style, bad)
		out.Track.Transition.Tenths = resolveValue(tb.Transition.Tenths, tl.Transition.Tenths, tr.Transition.Tenths, bad)
	} else if tb.Width > 0 && tl.Width > 0 && tr.Width > 0 {
		motion := mergeMotion(tb.Motion, tl.Motion, tr.Motion, bad)
		tb.Motion, tl.Motion, tr.Motion = Motion{}, Motion{}, Motion{}
		out.Track = resolveValue(tb, tl, tr, bad)
		out.Track.Motion = motion
	} else {
		out.Track = resolveValue(tb, tl, tr, bad)
	}
	out.Track.Gain = gain
	out.Track.Voice = voice
	return out
}

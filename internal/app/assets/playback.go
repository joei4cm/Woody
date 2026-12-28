package assets

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// Source is evaluated on each paint under the model lock. A revoked file
// must disappear even if a previous decoder has already returned its pixels.
// Load may only read an existing artifact. It runs outside the render thread.
type TimelinePreview struct {
	Sound         func(int, string) SoundSource
	Session       *SoundSession
	Scope, Aspect string
	Source        func(int) CutSource
}
type CutSource struct {
	Digest string
	Still  ui.ImageSource
	Load   func(context.Context) ([]byte, error)
}

type cutLayer struct {
	opacity           float32
	id, number, frame int
	width, left, top  float64
}
type cutFrame struct {
	current   int
	layers    []cutLayer
	seconds   float64
	estimated bool
}

// Sample trimmed source ranges separately from the clipped visible duration
// of an inset. A late overlay must not speed up to fit the remaining cut.
func cutAt(clips []TimelineClip, pos float64) cutFrame {
	var out cutFrame
	for _, clip := range clips {
		if clip.Trim.Track.Width == 0 && clip.span() <= 0 {
			out.estimated = true
		}
	}
	equalSlots := out.estimated
	span := func(clip TimelineClip) float64 {
		if equalSlots {
			return 3
		}
		if d := clip.span(); d > 0 {
			return float64(d)
		}
		return out.seconds
	}
	for _, clip := range clips {
		if clip.Trim.Track.Width == 0 {
			out.seconds += span(clip)
		}
	}
	if out.seconds <= 0 {
		return out
	}
	now := min(math.Nextafter(out.seconds, 0), max(0, pos*out.seconds))
	var prior TimelineClip
	appendLayer := func(clip TimelineClip, start float64) {
		duration := span(clip)
		visible := min(duration, out.seconds-start)
		dt := now - start
		tr := clip.Trim.Track
		progress := 0.
		if tr.Motion.CustomCurve() && !equalSlots && clip.span() > 0 {
			// Match FFmpeg's whole-frame placement and final visible key even
			// when this inset is shortened by the end of the main track.
			fps := float64(timelineRate(clips))
			total := max(1, int(math.Round(out.seconds*fps)))
			first := total * tr.Start / 100
			count := min(total-first, max(1, int(math.Round(duration*fps))))
			frame := min(total-1, int(math.Floor(max(0., pos)*float64(total)+1e-7))) - first
			if frame < 0 || frame >= count {
				return
			}
			dt = float64(frame) / fps
			progress = float64(frame) / float64(max(1, count-1))
		} else if dt < 0 || now >= start+visible || visible <= 0 {
			return
		} else {
			progress = dt / visible
		}
		count, _ := clip.scale()
		first, end := clip.Trim.Bounds(count)
		sample := float64(first) + float64(end-first)*dt/duration
		layer := cutLayer{opacity: 1, id: clip.ID, number: clip.Number, width: 1, frame: min(29, max(0, int(sample*30/float64(count))))}
		if tr.Width > 0 {
			layer.width = float64(tr.Width) / 100
			x, y := tr.Position(progress)
			layer.left, layer.top = (1-layer.width)*x, (1-layer.width)*y
		} else {
			out.current = clip.Number
			if tr.Transition.Style != "" {
				out.transition(prior, &layer, tr.Transition, dt, duration, timelineRate(clips))
			}
		}
		out.layers = append(out.layers, layer)
	}
	start := 0.0
	for _, clip := range clips {
		if clip.Trim.Track.Width == 0 {
			appendLayer(clip, start)
			prior = clip
			start += span(clip)
		}
	}
	for _, clip := range clips {
		if clip.Trim.Track.Width > 0 {
			if clip.span() == 0 {
				out.estimated = true
			}
			appendLayer(clip, out.seconds*float64(clip.Trim.Track.Start)/100)
		}
	}
	return out
}

type cutRequest struct {
	key    string
	cancel context.CancelFunc
	result chan Reel
}
type cutPlayer struct {
	audio         soundMix
	audible       bool
	scope         string
	open, playing bool
	pos           float64
	last          time.Time
	reels         map[string]Reel
	request       *cutRequest
}

func (p *cutPlayer) stop() { p.audio.pause(); p.playing = false; p.last = time.Time{} }
func (p *cutPlayer) cancel() {
	if p.request != nil {
		p.request.cancel()
		p.request = nil
	}
}
func (p *cutPlayer) close() {
	p.audio.reset()
	p.cancel()
	*p = cutPlayer{}
}

// At most three 30-frame strips and one in-flight request, even for
// fully overlapping edits. Further layers use verified static posters.
const maxReels = 3

func (p *cutPlayer) update(sources []CutSource, visible bool) {
	keys := make([]string, 0, maxReels)
	if visible {
		for _, src := range sources {
			if len(keys) == maxReels {
				break
			}
			if src.Digest != "" && src.Load != nil && !slices.Contains(keys, src.Digest) {
				keys = append(keys, src.Digest)
			}
		}
	}
	for k := range p.reels {
		if !slices.Contains(keys, k) {
			delete(p.reels, k)
		}
	}
	if q := p.request; q != nil {
		if !slices.Contains(keys, q.key) {
			p.cancel()
		} else {
			select {
			case frames := <-q.result:
				p.reels[q.key] = frames
				p.cancel()
			default:
				return
			}
		}
	}
	if !visible {
		p.stop()
		return
	}
	if p.reels == nil {
		p.reels = map[string]Reel{}
	}
	for _, s := range sources {
		if _, ok := p.reels[s.Digest]; ok || !slices.Contains(keys, s.Digest) || s.Load == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		q := &cutRequest{s.Digest, cancel, make(chan Reel, 1)}
		p.request = q
		go func() {
			defer cancel()
			var reel Reel
			if data, err := s.Load(ctx); err == nil && ctx.Err() == nil {
				reel, _ = DecodeReel(data)
			}
			q.result <- reel
		}()
		break
	}
}
func (p *cutPlayer) toggle(c *ui.Context, touch bool) {
	title := locale.T(c, "静音预演")
	if p.audible {
		title = locale.T(c, "音画预演")
	}
	h := float32(28)
	if touch {
		h = 44
	}
	b := Control(c).Label(title).Tooltip(title).Height(h).MinWidth(h).MaxWidth(140).Padding(0, 6).Gap(4).Shrink(1).Radius(7).Center()
	fg := Selection(c, b, b, p.open)
	b.Children(func() {
		icon := reelPlay
		if p.open {
			icon = cutRemove
		}
		PressIcon(c, b, icon).TextColor(fg)
		ui.Text(c, title).SingleLine().Shrink(1).FontSize(12).TextColor(fg)
	})
	if b.Clicked() {
		if p.open {
			p.close()
		} else {
			p.open = true
		}
	}
}
func (p *cutPlayer) view(c *ui.Context, touch bool, clips []TimelineClip, preview *TimelinePreview) {
	now := c.Now()
	t := c.Theme()
	frame := cutAt(clips, p.pos)
	if len(frame.layers) == 0 {
		p.close()
		return
	}
	panel := ui.Column(c).Gap(2)
	visible := c.WindowActive() && panel.InView()
	load := func() []CutSource {
		sources := make([]CutSource, len(frame.layers))
		for j, k := range frame.layers {
			sources[j] = preview.Source(k.id)
		}
		// Keep recent neighbors during a scrub only while the original
		// grant and input digest still match. Never prefetch other clips.
		if len(p.reels) > 0 && len(sources) < maxReels {
			for _, clip := range clips {
				if len(sources) >= maxReels {
					break
				}
				src := preview.Source(clip.ID)
				if _, loaded := p.reels[src.Digest]; loaded && !slices.ContainsFunc(sources, func(s CutSource) bool { return s.Digest == src.Digest }) {
					sources = append(sources, src)
				}
			}
		}
		return sources
	}
	sources := load()
	p.update(sources, visible)
	if p.audio.ctx != nil && p.audio.ctx.Err() != nil {
		p.stop()
	}
	syncSound := p.audio.prepare(preview, clips, frame, p.pos, visible, p.playing, p.request == nil)
	if p.playing {
		// Freeze while a new clip is decoding. No intervals accumulate while
		// the app is in the background or a timeline is scrolled away.
		if p.request == nil && !p.last.IsZero() {
			if syncSound {
				p.pos = p.audio.position(p.pos)
			} else {
				p.pos = min(1, p.pos+min(.25, now.Sub(p.last).Seconds())/frame.seconds)
			}
			frame = cutAt(clips, p.pos)
			sources = load()
			p.update(sources, visible)
			if p.request != nil {
				p.audio.pause()
			}
		}
		p.last = now
		if p.pos >= 1 {
			p.stop()
		}
	}
	Enter(c, panel).Children(func() {
		w := max(float32(120), panel.Bounds().W)
		ratio := float32(16.0 / 9.0)
		switch preview.Aspect {
		case "1:1":
			ratio = 1
		case "9:16":
			ratio = 9.0 / 16.0
		}
		h := min(float32(158), w/ratio)
		width := h * ratio
		ui.Box(c).Height(h).Clip().Radius(9).Background(ui.Hex("#101617")).Center().Children(func() {
			ui.Box(c).Size(width, h).Clip().Background(ui.Hex("#000000")).Children(func() {
				for j, k := range frame.layers {
					src := sources[j]
					img := src.Still
					state := "缺少片段"
					if img != nil {
						state = "静帧"
					}
					if frames := p.reels[src.Digest]; len(frames) == 30 {
						img = frames[k.frame]
						state = ""
					} else if q := p.request; q != nil && q.key == src.Digest {
						state = "抽帧中"
					}
					layer := ui.Box(c).Absolute().Left(width*float32(k.left)).Top(h*float32(k.top)).Size(width*float32(k.width), h*float32(k.width)).Clip().Background(ui.Hex("#253031")).Center()
					layer.Opacity(k.opacity)
					layer.Children(func() {
						if img != nil {
							ui.Image(c, img).Fill().Fit(ui.Cover)
						}
						if state != "" {
							label := locale.T(c, state)
							tag := ui.Box(c).Absolute().Radius(4).Padding(2, 4).Background(ui.RGBA(10, 15, 20, .84)).MaxWidth(width * float32(k.width))
							if img != nil {
								tag.Bottom(3).Left(3)
							}
							uiText := fmt.Sprintf("%02d · %s", k.number, label)
							if width*float32(k.width) < 72 {
								uiText = label
							}
							tag.Children(func() { ui.Text(c, uiText).Tooltip(label).TextColor(ui.Hex("#ffffff")).FontSize(11).SingleLine() })
						}
					})
				}
			})
		})
		h = 30
		if touch {
			h = 44
		}
		ui.Row(c).Height(h).AlignItems(ui.Center).Gap(6).Children(func() {
			name := locale.T(c, "播放预览")
			if p.playing {
				name = locale.T(c, "暂停预览")
			}
			b := Control(c).Size(h, h).Label(name).Tooltip(name).Center().Radius(8).Background(t.Accent.Alpha(.1))
			b.Children(func() {
				if !p.playing {
					PressIcon(c, b, reelPlay).TextColor(t.Accent)
					return
				}
				ui.Row(c).Gap(3).Children(func() {
					for range 2 {
						ui.Box(c).Size(3, 12).Radius(1).Background(t.Accent)
					}
				})
			})
			if b.Clicked() {
				if p.playing {
					p.stop()
				} else {
					if p.pos >= 1 {
						p.pos = 0
					}
					p.playing = true
					p.last = now
				}
			}
			if p.audible {
				p.audio.control(c, h)
			}
			ui.Column(c).Height(h).Justify(ui.Center).Grow(1).Basis(0).Children(func() {
				if ui.Slider(c, &p.pos, 0, 1).Step(.001).Height(20).Label(locale.T(c, "播放头")).Changed() {
					p.stop()
					c.After(time.Millisecond)
				}
			})
			label := fmt.Sprintf("%02d   ≈ %.2f s", frame.current, p.pos*frame.seconds)
			if frame.estimated {
				label = fmt.Sprintf("%02d   %.1f%%", frame.current, p.pos*100)
			}
			ui.Text(c, label).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted).SingleLine()
		})
		if p.audible {
			p.audio.waveform(c, p.pos)
		}
		if frame.estimated {
			ui.Text(c, locale.T(c, "时长未知，按等长片段示意")).FontSize(11).TextColor(t.TextMuted)
		}
	})
	if p.playing || p.request != nil || p.audio.pending != nil || !p.audio.settle.IsZero() {
		c.After(time.Second / 10)
	}
}

package assets

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func timelineRate(clips []TimelineClip) int {
	rate := 6
	for _, clip := range clips {
		rate = max(rate, workflow.CutRate(clip.Model))
	}
	return rate
}

// The prior layer is the last visible sample of the preceding main clip.
// No source is loaded for a black start. Insets are rendered above the edit.
func (f *cutFrame) transition(prior TimelineClip, next *cutLayer, tr workflow.Transition, elapsed, span float64, fps int) {
	n := tr.Frames(int(math.Round(span*float64(fps))), fps)
	if n <= 0 || elapsed*float64(fps) >= float64(n) {
		return
	}
	u := elapsed * float64(fps) / float64(n)
	before := cutLayer{opacity: 1, width: 1}
	switch tr.Style {
	case workflow.PushLeft:
		before.left = -u
		next.left = 1 - u
	case workflow.DipBlack:
		if n >= 2 {
			mid := float64(n/2) / float64(n)
			before.opacity = float32((1 - u) * max(0, 1-u/mid))
			next.opacity = float32(u * max(0, (u-mid)/(1-mid)))
		} else {
			next.opacity = float32(u)
		}
	default:
		next.opacity = float32(u)
	}
	if prior.Trim != nil {
		count, _ := prior.scale()
		_, end := prior.Trim.Bounds(count)
		before.id, before.number = prior.ID, prior.Number
		before.frame = max(0, (30*end-1)/count)
		f.layers = append(f.layers, before)
	}
}

func transitionPanel(c *ui.Context, h float32, clips []TimelineClip, at int, player *cutPlayer) {
	tr := func(key string) string { return locale.T(c, key) }
	t := c.Theme()
	current := clips[at]
	fx := &current.Trim.Track.Transition
	prior, total, start := 0, float64(0), float64(0)
	unknown := unknownCutDuration(clips)
	for i, clip := range clips {
		if clip.Trim.Track.Width > 0 {
			continue
		}
		span := float64(clip.span())
		if unknown {
			span = 3
		}
		if i < at {
			prior = clip.Number
			start += span
		}
		total += span
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, tr("镜头转场")).FontSize(12).FontWeight(550).SingleLine().Shrink(1)
		label := tr("黑场")
		if prior != 0 {
			label = fmt.Sprintf("%02d", prior)
		}
		ui.Text(c, fmt.Sprintf("%s  →  %02d", label, current.Number)).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted).SingleLine()
		ui.Spacer(c)
	})
	ui.Row(c).Gap(4).Children(func() {
		for _, option := range []struct{ key, style string }{
			{"硬切", ""}, {"叠化", workflow.Dissolve}, {"淡黑", workflow.DipBlack}, {"左推", workflow.PushLeft},
		} {
			name := tr(option.key)
			active := option.style == fx.Style
			b := Control(c).Label(name).Tooltip(name).Height(max(42, h+4)).Basis(0).Grow(1).Radius(7).Center().Gap(3)
			fg := Selection(c, b, b, active)
			if active {
				b.Background(t.Accent.Alpha(.11))
			}
			// A stationary diagram under reduced motion. Animate only while
			// inspecting a tile, never throughout idle playback.
			u := float32(.5)
			if option.style != "" && (b.Hovered() || b.Pressed()) && !c.Preferences().ReduceMotion {
				u = .5 - .45*float32(math.Cos(float64(Cycle(c, b, 1600*time.Millisecond, true))*math.Pi*2))
			}
			b.Children(func() {
				ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Box(c).Size(32, 13).Draw(func(p *ui.Painter, r ui.Rect) {
						stroke := func(points ...[2]float32) { p.StrokePolyline(points, 1.7, fg) }
						x, y := r.X, r.Y+1
						switch option.style {
						case workflow.Dissolve:
							a := 32 * u
							p.Fill(ui.Rect{X: x, Y: y, W: 20, H: 11}, fg.Alpha(.25+.5*(1-u)), 3)
							p.Fill(ui.Rect{X: x + 12, Y: y, W: 20, H: 11}, fg.Alpha(.25+.5*u), 3)
							p.Line(x+a, y, x+a, y+11, 1, fg)
						case workflow.DipBlack:
							p.Fill(ui.Rect{X: x, Y: y, W: 32, H: 11}, t.Text.Alpha(.1), 3)
							stroke([2]float32{x + 2, y + 1}, [2]float32{x + 8 + 16*u, y + 10}, [2]float32{x + 30, y + 1})
						case workflow.PushLeft:
							a := x + 26 - 20*u
							stroke([2]float32{a + 4, y + 1}, [2]float32{a, y + 5.5}, [2]float32{a + 4, y + 10})
							p.Line(a+1, y+5.5, x+31, y+5.5, 1.7, fg)
						default:
							p.Fill(ui.Rect{X: x, Y: y, W: 14, H: 11}, fg.Alpha(.35), 2)
							p.Fill(ui.Rect{X: x + 17, Y: y, W: 14, H: 11}, fg, 2)
						}
					})
					ui.Text(c, name).FontSize(12).TextColor(fg).SingleLine()
				})
			})
			if b.Clicked() && !active {
				fx.Style = option.style
				if fx.Style == "" {
					fx.Tenths = 0
				} else if fx.Tenths == 0 {
					fx.Tenths = 6
				}
			}
		}
	})
	if fx.Style == "" {
		return
	}
	Change(c, ui.Column(c).Gap(3), fx.Style).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			k := tr("转场时长")
			ui.Text(c, k).Tooltip(k).Width(62).SingleLine().FontSize(12).TextColor(t.TextMuted)
			n := float64(fx.Tenths)
			ui.StepSlider(c, &n, 2, 20, 1).Label(k).Height(h).Grow(1).Basis(0)
			fx.Tenths = int(n)
			ui.Text(c, fmt.Sprintf("%.1f s", n/10)).FontFeatures("tnum").Width(38).FontSize(12)
			if player != nil {
				key := tr("定位到转场")
				b := Control(c).Label(key).Tooltip(key).Size(h, h).Radius(7).Center()
				b.Children(func() {
					ui.Box(c).Size(18, 18).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Line(r.X+9, r.Y+1, r.X+9, r.Y+17, 1.7, t.Accent)
						p.StrokePolyline([][2]float32{{r.X + 2, r.Y + 6}, {r.X + 5, r.Y + 9}, {r.X + 2, r.Y + 12}}, 1.6, t.Accent)
						p.StrokePolyline([][2]float32{{r.X + 16, r.Y + 6}, {r.X + 13, r.Y + 9}, {r.X + 16, r.Y + 12}}, 1.6, t.Accent)
					})
				})
				if b.Clicked() && total > 0 {
					duration := float64(current.span())
					if unknown {
						duration = 3
					}
					fps := timelineRate(clips)
					frames := fx.Frames(int(math.Round(duration*float64(fps))), fps)
					player.stop()
					player.pos = (start + float64(frames)/(2*float64(fps))) / total
					player.open = true
				}
			}
		})
		note := "衔接前一镜尾帧，保留声音和时长。"
		if prior == 0 {
			note = "首个镜头从黑场进入。"
		}
		if !unknown && float64(current.span()) <= float64(fx.Tenths)/10 {
			note = "转场将按片段长度缩短。"
		}
		ui.Text(c, tr(note)).FontSize(12).TextColor(t.TextMuted)
	})
}

func unknownCutDuration(clips []TimelineClip) bool {
	for _, clip := range clips {
		if clip.Trim.Track.Width == 0 && clip.span() == 0 {
			return true
		}
	}
	return false
}

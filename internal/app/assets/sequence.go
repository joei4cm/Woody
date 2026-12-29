package assets

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// TimelineClip references only authored values. Selection and drag state stay
// local, and can't contend with a paired editor's selection.
type TimelineClip struct {
	Curves, Transitions bool
	ID, Number          int
	Model               string
	Sample              workflow.Sampling
	Trim                *workflow.Trim
}

type timelineDrag int

var (
	cutPrevious = Icon("back")
	cutNext     = Icon("forward")
	cutReset    = Icon("edit-undo")
	cutRemove   = Icon("close")
)

// Use native frame edges for local graphs, tenths of a second for Seedance,
// and percentages when an MCP service doesn't declare the source duration.
func (clip TimelineClip) scale() (count, rate int) {
	p := workflow.VideoProfile(clip.Model)
	if p.FPS > 0 {
		return p.Frames, p.FPS
	}
	if workflow.IsSeedance(clip.Model) {
		seconds, _ := clip.Sample.ClipSettings()
		return seconds * 10, 10
	}
	return 100, 0
}

func (clip TimelineClip) span() float32 {
	count, rate := clip.scale()
	if rate == 0 {
		return 0
	}
	a, b := clip.Trim.Bounds(count)
	return float32(b-a) / float32(rate)
}

func (clip TimelineClip) label() string {
	if span := clip.span(); span > 0 {
		return fmt.Sprintf("%.2f s", span)
	}
	return fmt.Sprintf("%g%%", float64(1000-clip.Trim.Head-clip.Trim.Tail)/10)
}

// The ruler stays proportional even when the touch targets below must wrap.
// Unknown durations use one slot per clip instead of invented seconds.
func timelineRuler(c *ui.Context, clips []TimelineClip, at int, player *cutPlayer, touch bool) {
	t := c.Theme()
	total := float32(0)
	for _, clip := range clips {
		d := clip.span()
		if d == 0 {
			total = 0
			break
		}
		total += d
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, locale.T(c, "时间轴")).SingleLine().Shrink(1).FontSize(13).FontWeight(600)
		if player != nil {
			player.toggle(c, touch)
		}
		ui.Spacer(c)
		label := fmt.Sprintf("%02d / %02d", max(0, at+1), len(clips))
		if at < 0 {
			label = fmt.Sprintf("%s  %02d", locale.T(c, "主轨"), len(clips))
		}
		if player != nil && player.open {
			label = ""
		}
		if total > 0 {
			label += fmt.Sprintf("   ≈ %.2f s", total)
		}
		ui.Text(c, label).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted)
	})
	if player != nil && player.open {
		return
	}
	ui.Box(c).Height(21).Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X
		for j, clip := range clips {
			fraction := 1 / float32(len(clips))
			if total > 0 {
				fraction = clip.span() / total
			}
			w := r.W * fraction
			color := t.Accent.Alpha(.25)
			if j == at {
				color = t.Accent
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + 11, W: max(1, w-1), H: 8}, color, 2)
			if tr := clip.Trim.Track.Transition; tr.Style != "" && w > 5 {
				duration := clip.span()
				if total <= 0 {
					duration = 3
				}
				span := min(w-1, max(4, w*float32(tr.Tenths)/10/duration))
				p.Fill(ui.Rect{X: x, Y: r.Y + 11, W: span, H: 8}, t.Surface.Alpha(.45), 2)
				p.StrokePolyline([][2]float32{{x + 1, r.Y + 18}, {x + span - 1, r.Y + 12}}, 1, t.TextMuted)
				p.StrokePolyline([][2]float32{{x + 1, r.Y + 12}, {x + span - 1, r.Y + 18}}, 1, t.TextMuted)
			}
			x += w
		}
		if total > 0 && r.W > 1 {
			step := float32(.25)
			for total/step > r.W/8 {
				step *= 2
			}
			ticks := int(math.Floor(float64(total / step)))
			for k := 1; k <= ticks; k++ {
				x := r.X + float32(k)*step/total*r.W
				if x > r.X+r.W {
					break
				}
				h := float32(4)
				if k%4 == 0 {
					h = 8
				}
				p.Line(x, r.Y+8-h, x, r.Y+8, 1, t.TextMuted.Alpha(.55))
			}
		}
		for _, x := range []float32{r.X, r.X + r.W - 1} {
			p.Line(x, r.Y, x, r.Y+9, 1, t.TextMuted)
		}
	})
}

// CutTimeline edits source trims in place. The caller owns the order slice and
// handles disconnect so existing wiring, undo and sync rules still apply.
func CutTimeline(c *ui.Context, touch bool, clips []TimelineClip, order []int, remove func(int)) {
	CutTracks(c, touch, clips, order, remove, nil, false, false, nil)
}
func CutTracks(c *ui.Context, touch bool, clips []TimelineClip, order []int, remove func(int), materials []link.Output, enabled, keyframes bool, preview *TimelinePreview) {
	if len(clips) == 0 || len(clips) != len(order) {
		return
	}
	t := c.Theme()
	tr := func(key string) string { return locale.T(c, key) }
	h := float32(30)
	if touch {
		h = 44
	}
	root := ui.Column(c).Gap(6).Direction(ui.LeftToRight)
	selected := ui.Local(root, "take", func() int { return clips[0].ID })
	index := func(id int) int { return slices.IndexFunc(clips, func(v TimelineClip) bool { return v.ID == id }) }
	at := index(*selected)
	if at < 0 {
		at = 0
		*selected = clips[0].ID
	}
	move := func(from, to int) {
		if from == to || from < 0 || to < 0 || to >= len(order) {
			return
		}
		*selected = clips[from].ID
		v := order[from]
		if to < from {
			copy(order[to+1:from+1], order[to:from])
		} else {
			copy(order[from:to], order[from+1:to+1])
		}
		order[to] = v
	}
	root.Children(func() {
		var main []TimelineClip
		primary := -1
		for i, src := range clips {
			if src.Trim.Track.Width != 0 {
				continue
			}
			if i == at {
				primary = len(main)
			}
			main = append(main, src)
		}
		var player *cutPlayer
		if len(main) > 0 {
			if preview != nil {
				player = ui.Local(root, "playback", func() cutPlayer { return cutPlayer{} })
				if player.scope != preview.Scope {
					player.close()
					player.scope = preview.Scope
				}
				player.audible = hasAudio(clips)
				if preview.Monitor != nil {
					preview.Monitor.player = player
				}
				root.OnUnmount(func() {
					player.close()
					if preview.Monitor != nil && preview.Monitor.player == player {
						preview.Monitor.player = nil
					}
				})
			}
			timelineRuler(c, main, primary, player, touch)
			if player != nil && player.open && (preview.Monitor == nil || !preview.Monitor.Wide) {
				player.view(c, touch, clips, preview, 0)
			}
		} else {
			if preview != nil {
				ui.Local(root, "playback", func() cutPlayer { return cutPlayer{} }).close()
			}
			ui.Text(c, tr("至少保留一个主轨片段")).FontSize(12).TextColor(t.Warning)
		}
		if enabled && (player == nil || !player.open) {
			trackRuler(c, clips, at)
		}
		known := !slices.ContainsFunc(clips, func(clip TimelineClip) bool { return clip.span() == 0 })
		ui.Row(c).Gap(4).Wrap().Children(func() {
			for j, clip := range clips {
				weight := float32(1)
				if known {
					weight = clip.span()
				}
				number := fmt.Sprintf("%02d", clip.Number)
				label := number
				if clip.Trim.Track.Width > 0 {
					label = "V " + label
				}
				name := tr("时间轴") + " · " + number
				b := Control(c.Key(clip.ID)).Label(name).Tooltip(name + " · " + clip.Model + " · " + clip.label()).Drag(timelineDrag(clip.ID)).Height(h).Grow(weight).Basis(0).MinWidth(h + 6).Radius(7).Center()
				_, over := ui.DragOver[timelineDrag](b)
				fg := Selection(c, b, b, at == j || over)
				var img ui.ImageSource
				if player != nil && player.open {
					src := preview.Source(clip.ID)
					img = src.Still
					if reel := player.reels[src.Digest]; len(reel) == 30 {
						count, _ := clip.scale()
						first, last := clip.Trim.Bounds(count)
						img = reel[min(29, 15*(first+last)/count)]
					}
				}
				if at == j || over {
					b.Background(t.Accent.Alpha(.10)).InsetShadow(0, 0, 0, 1, t.Accent.Alpha(.7))
				} else {
					b.Background(t.TextMuted.Alpha(.065))
				}
				if img != nil {
					b.Height(max(h, 44)).Clip().Radius(8)
				}
				b.Children(func() {
					if img != nil {
						ui.Box(c).Absolute().Top(2).Left(2).Right(2).Bottom(2).Radius(6).Clip().Children(func() {
							ui.Image(c, img).Fill().Fit(ui.Cover)
							if at != j && !over {
								ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(monitorBase.Alpha(.36))
							}
							ui.Box(c).Absolute().Left(4).Bottom(4).Padding(1, 4).Radius(4).Background(monitorBase.Alpha(.84)).Children(func() {
								ui.Text(c, label).FontSize(11).FontWeight(600).SingleLine().TextColor(monitorInk).FontFeatures("tnum")
							})
						})
					} else {
						ui.Text(c, label).FontFeatures("tnum").FontWeight(600).FontSize(13).TextColor(fg)
					}
				})
				if b.Clicked() {
					*selected = clip.ID
					at = j
					if player != nil && player.open {
						player.seek(clipStart(clips, j))
					}
				}
				if source, ok := ui.Drop[timelineDrag](b); ok {
					move(index(int(source)), j)
				}
			}
		})
		clip := clips[at]
		icon := func(svg *ui.SVG, label string, disabled bool) bool {
			b := Control(c).Label(tr(label)).Tooltip(tr(label)).Disabled(disabled).Size(h, h).Radius(7).Center()
			color := Selection(c, b, b, false)
			if disabled {
				color = color.Alpha(.4)
			}
			b.Children(func() { PressIcon(c, b, svg).TextColor(color) })
			return b.Clicked() && !disabled
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			label := workflow.VideoProfile(clip.Model).Name
			if label == "" {
				label = tr("选择模型")
			}
			Change(c, ui.Column(c).Grow(1).Basis(0), clip.ID).Children(func() {
				ui.Text(c, fmt.Sprintf("%02d · %s", clip.Number, label)).FontSize(12).SingleLine().Tooltip(label).FontWeight(550)
				ui.Text(c, clip.label()).FontSize(12).FontFeatures("tnum").TextColor(t.Accent)
			})
			if icon(cutPrevious, "上移", at == 0) {
				move(at, at-1)
			}
			if icon(cutNext, "下移", at == len(clips)-1) {
				move(at, at+1)
			}
			if icon(cutReset, "重置", *clip.Trim == (workflow.Trim{})) {
				*clip.Trim = workflow.Trim{}
			}
			if icon(cutRemove, "断开连接", false) {
				remove(at)
			}
		})
		if enabled && trackPanel(c, root, h, clips, at, materials, keyframes, player) {
			return
		}
		count, rate := clip.scale()
		start, end := clip.Trim.Bounds(count)
		low, high := float64(start), float64(end)
		if ui.RangeSlider(c.Key(clip.ID), &low, &high, 0, float64(count), 1).Height(h).Label(tr("保留区间")).Changed() {
			minFrames := (count + 9) / 10
			if int(low) != start {
				start = max(0, min(int(low), end-minFrames))
				end = max(end, minFrames)
			} else {
				end = min(count, max(start+minFrames, int(high)))
				start = min(start, count-minFrames)
			}
			perMille := func(n int) int { return (1000*n + count/2) / count }
			*clip.Trim = workflow.Trim{Track: clip.Trim.Track, Head: perMille(start), Tail: perMille(count - end)}
		}
		stamp := func(v int) string {
			if rate == 0 {
				return fmt.Sprintf("%d%%", v)
			}
			return fmt.Sprintf("%.2f s", float64(v)/float64(rate))
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr("入点")).FontSize(12).SingleLine().Shrink(1).TextColor(t.TextMuted)
			ui.Text(c, stamp(start)).FontSize(12).FontFeatures("tnum")
			ui.Spacer(c)
			ui.Text(c, tr("出点")).FontSize(12).SingleLine().Shrink(1).TextColor(t.TextMuted)
			ui.Text(c, stamp(end)).FontSize(12).FontFeatures("tnum")
		})
		ui.Text(c, tr("拖动片段排序，裁切仅用于合成。")).FontSize(12).TextColor(t.TextMuted)
	})
}

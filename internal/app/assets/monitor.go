package assets

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// The inspector owns the player. A wide workbench can paint it in the
// workspace instead, without creating another decoder or audio clock.
type CutMonitor struct {
	Wide   bool
	player *cutPlayer
}

func (m *CutMonitor) Present(c *ui.Context, touch bool, room float32, clips []TimelineClip, preview *TimelinePreview) bool {
	p := m.player
	if !m.Wide || p == nil || !p.open {
		return false
	}
	if preview.Scope != p.scope || len(clips) == 0 {
		p.close()
		return false
	}
	p.view(c, touch, clips, preview, room)
	return true
}

func (p *cutPlayer) seek(pos float64) {
	p.stop()
	p.pos = min(1, max(0, pos))
}

// Use precisely the same timebase as cutAt. Unknown durations have equal
// slots, and an inset's start is relative to the entire primary track.
func clipStart(clips []TimelineClip, index int) float64 {
	if index < 0 || index >= len(clips) {
		return 0
	}
	if layer := clips[index].Trim.Track; layer.Width > 0 {
		return float64(layer.Start) / 100
	}
	var elapsed, total float64
	var before, count int
	estimated := false
	for i, clip := range clips {
		if clip.Trim.Track.Width > 0 {
			continue
		}
		d := float64(clip.span())
		estimated = estimated || d <= 0
		total += d
		count++
		if i < index {
			before++
			elapsed += d
		}
	}
	if estimated || total == 0 {
		return float64(before) / float64(max(count, 1))
	}
	return elapsed / total
}

var (
	monitorBase = ui.Hex("#171b20")
	monitorSoft = ui.Hex("#242a31")
	monitorInk  = ui.Hex("#f5f8fb")
	monitorDim  = ui.Hex("#b5c1cb")
	monitorMint = ui.Hex("#85e6c7")
)

func clockText(seconds float64) string {
	cs := int(math.Round(seconds * 100))
	return fmt.Sprintf("%02d:%02d.%02d", cs/6000, cs/100%60, cs%100)
}

func (p *cutPlayer) monitorHeading(c *ui.Context, frame cutFrame, aspect string, h float32) {
	tr := func(s string) string { return locale.T(c, s) }
	if aspect == "" {
		aspect = "16:9"
	}
	ui.Row(c).Height(h).Padding(0, 6, 0, 14).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(monitorMint)
		ui.Text(c, tr("监看器")).FontSize(13).FontWeight(600).SingleLine().Shrink(1).TextColor(monitorInk)
		ui.Text(c, fmt.Sprintf("/   %02d", frame.current)).FontSize(12).FontFeatures("tnum").TextColor(monitorDim)
		ui.Spacer(c)
		ui.Text(c, aspect).FontFeatures("tnum").FontSize(12).TextColor(monitorDim)
		b := Control(c).Label(tr("关闭预演")).Tooltip(tr("关闭预演")).Size(h, h).Center().Radius(7)
		if b.Hovered() || b.Pressed() {
			b.Background(monitorSoft)
		}
		b.Children(func() { PressIcon(c, b, cutRemove).TextColor(monitorInk) })
		if b.Clicked() {
			c.After(time.Millisecond)
			p.close()
		}
	})
}

// A seekable strip reuses already authorized frames. Never start another
// decoder for off-screen clips. Unknown shots show just their ordinal.
func (p *cutPlayer) filmstrip(c *ui.Context, preview *TimelinePreview, clips []TimelineClip, frame cutFrame) {
	bar := Control(c).Height(54).Radius(6).Clip().Label(locale.T(c, "沿时间轴拖动")).Background(monitorSoft)
	width := bar.Bounds().W
	if width <= 0 {
		return
	}
	x, _, over := bar.PointerPosition()
	_, _, down := bar.Dragged()
	if down || over && bar.Clicked() {
		p.seek(float64(x / width))
		c.After(time.Millisecond)
	}
	bar.Children(func() {
		for i, clip := range clips {
			if clip.Trim.Track.Width > 0 {
				continue
			}
			start, end := clipStart(clips, i), 1.
			for j := i + 1; j < len(clips); j++ {
				if clips[j].Trim.Track.Width == 0 {
					end = clipStart(clips, j)
					break
				}
			}
			left, w := float32(start)*width, float32(end-start)*width
			if w < 1 {
				continue
			}
			src := preview.Source(clip.ID)
			reel := p.reels[src.Digest]
			count, rate := clip.scale()
			first, last := clip.Trim.Bounds(count)
			cells := min(18, max(1, int(math.Round(float64(w/86)))))
			ui.Box(c).Absolute().Left(left).Top(0).Size(max(1, w-2), 54).Clip().Radius(5).Background(monitorSoft).Children(func() {
				ui.Row(c).Fill().Children(func() {
					for k := 0; k < cells; k++ {
						img := src.Still
						if len(reel) == 30 {
							f := first + (last-first)*(2*k+1)/(2*cells)
							img = reel[min(29, 30*f/count)]
						}
						if img != nil {
							ui.Image(c, img).Fit(ui.Cover).Grow(1).Basis(0)
						}
					}
				})
				if frame.current != clip.Number {
					ui.Box(c).Absolute().Left(0).Top(0).Size(w, 54).Background(monitorBase.Alpha(.4))
				}
				if w > 36 {
					title := fmt.Sprintf("%02d", clip.Number)
					if w > 134 && rate > 0 {
						title += "   ·   " + clip.label()
					}
					ui.Box(c).Absolute().Left(5).Bottom(5).Radius(4).Padding(2, 5).Background(monitorBase.Alpha(.84)).Children(func() {
						ui.Text(c, title).FontSize(11).FontWeight(550).FontFeatures("tnum").TextColor(monitorInk)
					})
				}
			})
		}
		x := float32(p.pos) * (width - 2)
		ui.Box(c).Absolute().Left(x).Top(0).Size(2, 54).Background(monitorMint)
		ui.Box(c).Absolute().Left(max(0, x-3)).Top(0).Size(8, 5).Radius(2).Background(monitorMint)
	})
}

func (p *cutPlayer) transport(c *ui.Context, h float32, frame cutFrame, wide bool) {
	tr := func(s string) string { return locale.T(c, s) }
	ui.Row(c).Height(h).Gap(6).AlignItems(ui.Center).Children(func() {
		label := tr("播放预览")
		if p.playing {
			label = tr("暂停预览")
		}
		b := Control(c).Label(label).Tooltip(label).Size(h, h).Center()
		b.Children(func() {
			tint := monitorInk
			if b.Pressed() || b.Hovered() {
				tint = monitorMint
			}
			ui.Box(c).Size(28, 28).Radius(14).Center().Background(tint).Children(func() {
				if !p.playing {
					PressIcon(c, b, reelPlay).TextColor(monitorBase)
					return
				}
				ui.Row(c).Gap(3).Children(func() {
					for range 2 {
						ui.Box(c).Size(3, 11).Radius(1).Background(monitorBase)
					}
				})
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
				p.last = c.Now()
			}
		}
		if p.audible {
			p.audio.control(c, h)
		}
		ui.Column(c).Height(h).Justify(ui.Center).Grow(1).Basis(0).Children(func() {
			if ui.Slider(c, &p.pos, 0, 1).Step(.001).Height(20).Label(tr("播放头")).Changed() {
				p.stop()
				c.After(time.Millisecond)
			}
		})
		at := clockText(p.pos * frame.seconds)
		if frame.estimated {
			at = fmt.Sprintf("%.1f%%", p.pos*100)
		}
		ui.Text(c, at).FontSize(12).FontFeatures("tnum").TextColor(monitorInk).SingleLine()
		if wide && !frame.estimated {
			ui.Text(c, "/ "+clockText(frame.seconds)).FontFeatures("tnum").FontSize(12).TextColor(monitorDim).SingleLine()
		}
	})
}

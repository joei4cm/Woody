package assets

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

// Undeclared source durations use an open-ended mark. Its left edge
// shows the exact placement. Never invent a waveform or clip duration.
func trackRuler(c *ui.Context, clips []TimelineClip, at int) {
	t := c.Theme()
	total := float32(0)
	for _, clip := range clips {
		if clip.Trim.Track.Width == 0 {
			if clip.span() == 0 {
				total = 0
				break
			}
			total += clip.span()
		}
	}
	lane := func(label string, pos int, span float32, col ui.Color, selected bool) {
		height := float32(12)
		if selected {
			height = 16
		}
		ui.Box(c).Height(height).Radius(3).Background(t.TextMuted.Alpha(.07)).Draw(func(p *ui.Painter, r ui.Rect) {
			offset := r.W * float32(pos) / 100
			w := r.W - offset
			if span > 0 && total > 0 {
				w = min(w, r.W*span/total)
			}
			tint := col.Alpha(.14)
			if selected {
				tint = col.Alpha(.32)
			}
			p.Fill(ui.Rect{X: r.X + offset, Y: r.Y, W: w, H: r.H}, tint, 3)
			p.Fill(ui.Rect{X: r.X + offset, Y: r.Y, W: min(3, w), H: r.H}, col, 2)
		}).Padding(0, 5).Justify(ui.Center).Children(func() {
			ui.Text(c, label).FontFeatures("tnum").FontSize(10).FontWeight(550).TextColor(t.TextMuted).SingleLine()
		})
	}
	for i, clip := range clips {
		tr := clip.Trim.Track
		if tr.Width > 0 {
			lane(fmt.Sprintf("V · %02d", clip.Number), tr.Start, clip.span(), t.Accent, i == at)
		}
	}
	for i, clip := range clips {
		if v := clip.Trim.Track.Voice; v.ID != "" {
			lane(fmt.Sprintf("A · %02d  /  %.4s    %d%%", clip.Number, v.ID, v.Gain), v.Start, 0, t.Warning, i == at)
		}
	}
}

func trackPanel(c *ui.Context, root ui.Element, h float32, clips []TimelineClip, at int, items []link.Output, keyframes bool, player *cutPlayer) bool {
	tr := func(s string) string { return locale.T(c, s) }
	t := c.Theme()
	audio := ui.Local(root, "audio", func() bool { return false })
	clip := clips[at]
	track := &clip.Trim.Track
	tab := func(key string, on, disabled bool) bool {
		name := tr(key)
		b := Control(c).Label(name).Tooltip(name).Height(h).Basis(0).Grow(1).Center().Radius(7).Disabled(disabled)
		color := Selection(c, b, b, on)
		b.Children(func() { ui.Text(c, name).FontSize(13).FontWeight(550).SingleLine().TextColor(color) })
		return !disabled && b.Clicked()
	}
	ui.Row(c).Gap(3).Background(t.Background).Padding(3).Radius(9).Children(func() {
		inset := track.Width > 0
		if tab("主轨", !inset && !*audio, false) {
			track.Width, track.Corner, track.Start = 0, 0, 0
			track.Motion = workflow.Motion{}
			*audio = false
		}
		main := 0
		for _, s := range clips {
			if s.Trim.Track.Width == 0 {
				main++
			}
		}
		if tab("画中画", inset && !*audio, !inset && main <= 1) {
			if !inset {
				track.Width, track.Corner = 35, 3
				track.Transition = workflow.Transition{}
			}
			*audio = false
		}
		if tab("音轨", *audio, false) {
			*audio = true
		}
	})
	slider := func(key string, val *int, lo, hi int) {
		k := tr(key)
		n := float64(*val)
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, k).FontSize(12).SingleLine().Width(63).Tooltip(k).TextColor(t.TextMuted)
			ui.StepSlider(c, &n, float64(lo), float64(hi), 1).Label(k).Height(h).Grow(1).Basis(0)
			*val = int(n)
			ui.Text(c, fmt.Sprintf("%d%%", *val)).FontSize(12).FontFeatures("tnum").Width(36)
		})
	}
	if !*audio {
		if track.Width == 0 && clip.Transitions {
			transitionPanel(c, h, clips, at, player)
		}
		if track.Width > 0 {
			Enter(c, ui.Column(c)).Gap(2).Children(func() {
				if keyframes && track.Motion.Enabled {
					keyframePanel(c, h, clip.ID, clip.Curves, track, tab, slider)
				} else {
					ui.Row(c).Gap(4).Children(func() {
						for i, arrow := range []string{"↖", "↗", "↙", "↘"} {
							name := tr("画中画") + " " + arrow
							b := Control(c).Label(name).Tooltip(name).Height(h).Basis(0).Grow(1).Center().Radius(7)
							color := Selection(c, b, b, track.Corner == i)
							b.Children(func() {
								ui.Box(c).Size(24, 16).Radius(3).Background(color.Alpha(.13)).Draw(func(p *ui.Painter, r ui.Rect) {
									x, y := r.X+2, r.Y+2
									if i%2 == 1 {
										x += 11
									}
									if i >= 2 {
										y += 6
									}
									p.Fill(ui.Rect{X: x, Y: y, W: 9, H: 6}, color, 1.5)
								})
							})
							if b.Clicked() {
								track.Corner = i
							}
						}
						if keyframes {
							name := tr("关键帧")
							b := Control(c).Label(name).Tooltip(name).Height(h).Basis(0).Grow(2).Center().Radius(7)
							fg := Selection(c, b, b, false)
							b.Children(func() { ui.Text(c, name).FontSize(12).FontWeight(550).TextColor(fg).SingleLine() })
							if b.Clicked() {
								x, y := track.Corner%2*100, track.Corner/2*100
								track.Motion = workflow.Motion{Enabled: true, From: workflow.InsetPoint{X: x, Y: y}, To: workflow.InsetPoint{X: 100 - x, Y: 100 - y}}
							}
						}
					})
				}
				slider("缩放", &track.Width, 15, 100)
				slider("起点", &track.Start, 0, 99)
			})
		}
		return false
	}
	v := &track.Voice
	Change(c, ui.Column(c).Gap(3), clip.ID).Children(func() {
		slider("原声", &track.Gain, 0, 100)
		if track.Gain > 0 {
			ui.Text(c, tr("需要含原声的视频")).FontSize(12).TextColor(t.Warning)
		}
		var waves []link.Output
		for _, o := range items {
			if o.Valid() && o.Format == "wav" {
				waves = append(waves, o)
			}
		}
		box := ui.Column(c).Gap(5).Padding(8).Radius(9).Background(t.Accent.Alpha(.06))
		pick := ui.Local(box, "pick", func() bool { return false })
		box.Children(func() {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				name := "+  WAV"
				if v.ID != "" {
					name = fmt.Sprintf("WAV   ·   %.4s", v.ID)
				}
				if tab(name, *pick, len(waves) == 0) {
					*pick = !*pick
				}
				if v.ID != "" && tab("移除", false, false) {
					*v = workflow.Voice{}
					*pick = false
				}
			})
			if len(waves) == 0 {
				ui.Text(c, tr("先将 WAV 加入共享素材")).FontSize(12).TextColor(t.TextMuted)
			}
			if *pick {
				for _, item := range waves {
					name := "WAV   ·   " + item.Created.Local().Format("01-02 15:04") + "   ·   " + item.ID[:4]
					ui.Row(c).Children(func() {
						if tab(name, item.ID == v.ID, false) {
							if item.ID != v.ID {
								*v = workflow.Voice{ID: item.ID, Gain: 80}
							}
							*pick = false
						}
					})
				}
				return
			}
			if v.ID == "" {
				return
			}
			if !slices.ContainsFunc(waves, func(o link.Output) bool { return o.ID == v.ID }) {
				ui.Text(c, tr("缺少文件")).FontSize(12).TextColor(t.Warning)
				return
			}
			slider("音量", &v.Gain, 0, 100)
			slider("起点", &v.Start, 0, 99)
			a, b := float64(v.In), float64(100-v.Out)
			if ui.RangeSlider(c, &a, &b, 0, 100, 1).Label(tr("保留区间")).Height(h).Changed() {
				v.In = min(99, int(a))
				v.Out = max(0, 100-max(int(b), v.In+1))
			}
			ui.Text(c, fmt.Sprintf("%s  %d%%   –   %d%%", tr("保留区间"), v.In, 100-v.Out)).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted)
		})
	})
	return true
}

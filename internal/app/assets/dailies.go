package assets

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func TrialPicker(c *ui.Context, r workflow.Routine, choice *workflow.TrialChoice, touch bool, member, name string, ordinal func(int) int) {
	node := r.TrialTarget()
	if node == 0 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	h := float32(32)
	if touch {
		h = 44
	}
	toggle := func(label, detail string, on bool) bool {
		b := Control(c).Label(label).Role(ui.RoleCheckBox).Checked(on).MinHeight(h).Radius(8).Gap(8).Padding(5, 9).AlignItems(ui.Center)
		fg := Selection(c, b, b, on)
		b.Children(func() {
			if on {
				Symbol(c, cueCheck).TextColor(fg)
			} else {
				Symbol(c, shelfAdd).TextColor(fg)
			}
			ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(fg).Shrink(1)
			ui.Spacer(c)
			ui.Text(c, detail).FontSize(12).TextColor(fg).SingleLine().Shrink(1).FontFeatures("tnum")
		})
		return b.Clicked()
	}
	label := tr("自动试片")
	if toggle(label, fmt.Sprintf("#%02d   ·   ComfyUI  +1", ordinal(node-1)+1), choice.Node == node) {
		if choice.Node == node {
			*choice = workflow.TrialChoice{}
		} else {
			*choice = workflow.TrialChoice{Node: node}
		}
	}
	if choice.Node != node {
		return
	}
	Enter(c, ui.Column(c).Gap(5)).Children(func() {
		ui.Text(c, tr("换种子加拍一版，保留两版，按技术指标择优")).FontSize(12).TextColor(t.TextMuted)
		if member != "" && member != "fake" {
			if toggle("Agent · "+tr("复核"), name, choice.Judge == member) {
				if choice.Judge == member {
					choice.Judge = ""
				} else {
					choice.Judge = member
				}
			}
			if choice.Judge != "" {
				ui.Text(c, tr("仅发送抽检指标，可能计费")).FontSize(12).TextColor(t.TextMuted)
			}
		}
	})
}

func QualityPanel(c *ui.Context, trial workflow.Trial, q workflow.Quality, src ReviewPair, touch bool) {
	if !q.Checked && trial.Pick == 0 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	root := ui.Column(c).Gap(8).Radius(11).Background(t.Surface).Border(1, t.Border).Padding(11, 12)
	s := ui.Local(root, "comparison", func() reviewState { return reviewState{} })
	root.OnUnmount(s.close)
	available := trial.Pick > 0 && src.Key != "" && src.Load != nil
	if !available || s.key != "" && s.key != src.Key || !c.WindowActive() {
		s.close()
	}
	Enter(c, root).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Text(c, tr("成片抽检")).FontWeight(600).FontSize(14)
				if q.Samples > 0 {
					ui.Text(c, fmt.Sprintf("%d × %d   ·   %.2f s", q.Width, q.Height, float64(q.Millis)/1000)).FontFeatures("tnum").TextColor(t.TextMuted).FontSize(12)
				}
			})
			if available {
				h := float32(30)
				if touch {
					h = 44
				}
				label := tr("对比试片")
				if s.key != "" {
					label = tr("收起对比")
				}
				b := Control(c).Height(h).MinWidth(h).Padding(0, 9).Radius(8).Center().Gap(5).Label(label).Tooltip(label).Background(t.Accent.Alpha(.085))
				fg := Selection(c, b, b, s.key != "")
				if s.key == "" {
					fg = t.Accent
				}
				b.Children(func() {
					PressIcon(c, b, dividerIcon).TextColor(fg)
					ui.Text(c, "A / B").FontSize(12).FontWeight(600).TextColor(fg)
				})
				if b.Clicked() && c.WindowActive() {
					if s.key != "" {
						s.close()
					} else {
						s.start(src)
					}
				}
			}
		})
		if !root.InView() {
			s.player.Stop()
		}
		// Keep the expanded card in the scroll layout even when it moves
		// off screen. Collapsing it would move the user's reading position.
		if s.key != "" && root.Bounds().W >= 760 {
			ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(3).Basis(0).Gap(8).Children(func() { s.compare(c, touch) })
				ui.Column(c).Grow(2).Basis(0).Gap(14).Children(func() { qualityStats(c, trial, q) })
			})
			return
		}
		if s.key != "" {
			s.compare(c, touch)
		}
		qualityStats(c, trial, q)
	})
}

func qualityStats(c *ui.Context, trial workflow.Trial, q workflow.Quality) {
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	if trial.Pick > 0 {
		who := tr("自动试片")
		if trial.Used {
			who = "Agent · " + tr("复核")
		} else if trial.Requested {
			who = tr("已回到本机筛选")
		}
		pick := "A"
		if trial.Pick == trial.B {
			pick = "B"
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Radius(5).Padding(2, 7).Background(t.Accent.Alpha(.10)).Children(func() { ui.Text(c, tr("已采用")+" "+pick).FontSize(12).FontWeight(600).TextColor(t.Accent) })
			ui.Text(c, who).FontSize(12).TextColor(t.TextMuted).Shrink(1)
		})
	}
	ui.Box(c).Height(1).Background(t.Border)
	if q.Samples > 0 || trial.Pick != 0 {
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Width(42)
			for _, key := range []string{"黑场", "白场", "静帧"} {
				ui.Text(c, tr(key)).Basis(0).Grow(1).FontSize(11).FontWeight(550).TextColor(t.TextMuted)
			}
		})
	}
	metric := func(label string, g workflow.Quality, selected bool) {
		fg := t.TextMuted
		if selected {
			fg = t.Accent
		}
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Width(42).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(fg)
			if g.Samples == 0 {
				ui.Text(c, tr("无法抽检")).FontSize(12).TextColor(t.TextMuted)
				return
			}
			for i, n := range []int{g.Black, g.White, g.Still} {
				ui.Row(c).Basis(0).Grow(1).AlignItems(ui.Center).Gap(4).Children(func() {
					bar := fg
					if i < 2 && g.Black+g.White >= 25 || i == 2 && n >= 75 {
						bar = t.Warning
					}
					ui.Text(c, fmt.Sprintf("%d%%", n)).Width(34).FontSize(12).FontFeatures("tnum").TextColor(t.Text)
					ui.Box(c).Basis(0).Grow(1).Height(4).Radius(2).Background(t.TextMuted.Alpha(.15)).Draw(func(p *ui.Painter, r ui.Rect) {
						r.W *= float32(min(100, max(0, n))) / 100
						if r.W > 0 {
							p.Fill(r, bar, 2)
						}
					})
				})
			}
		})
	}
	if trial.Pick > 0 {
		metric(fmt.Sprintf("A  %02d", trial.A), trial.Grades[0], trial.Pick == trial.A)
		metric(fmt.Sprintf("B  %02d", trial.B), trial.Grades[1], trial.Pick == trial.B)
	}
	if trial.Pick == 0 || q.Assembled {
		metric("MP4", q, true)
	}
	if q.Samples > 0 {
		info := fmt.Sprintf("%d %s", q.Samples, tr("采样帧"))
		if q.Audio && q.DriftMS >= 0 {
			info += fmt.Sprintf("   ·   %s %d ms", tr("音画边界偏差"), q.DriftMS)
		} else if q.Audio {
			info += "   ·   " + tr("音轨")
		} else if q.ExpectedAudio {
			info += "   ·   " + tr("缺少音轨")
		}
		ui.Text(c, info).FontSize(12).TextColor(t.TextMuted)
		if q.Risk() > 0 {
			ui.Text(c, tr("建议回放核对，暗场和静帧可能是有意设计")).FontSize(12).TextColor(t.Accent)
		}
	}
}

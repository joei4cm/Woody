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

func QualityPanel(c *ui.Context, trial workflow.Trial, q workflow.Quality) {
	if !q.Checked && trial.Pick == 0 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	t := c.Theme()
	Enter(c, ui.Column(c).Gap(7).Radius(10).Background(t.Surface).Padding(11, 12)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, tr("成片抽检")).FontWeight(600).FontSize(14)
			if q.Samples > 0 {
				ui.Text(c, fmt.Sprintf("%d × %d   ·   %.2f s", q.Width, q.Height, float64(q.Millis)/1000)).FontFeatures("tnum").TextColor(t.TextMuted).FontSize(12)
			}
		})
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
			ui.Text(c, who+"    →    "+pick).FontWeight(550).TextColor(t.Accent).FontSize(13)
		}
		metrics := func(label string, g workflow.Quality, active bool) {
			fg := t.TextMuted
			if active {
				fg = t.Accent
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(fg)
				if g.Samples == 0 {
					ui.Text(c, tr("无法抽检")).FontSize(12).TextColor(t.TextMuted)
					return
				}
				for _, v := range []struct {
					key   string
					value int
				}{{"黑场", g.Black}, {"白场", g.White}, {"静帧", g.Still}} {
					ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
						ui.Text(c, fmt.Sprintf("%s %d%%", tr(v.key), v.value)).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
						ui.Box(c).Height(3).Radius(2).Background(t.SurfacePressed).Draw(func(p *ui.Painter, r ui.Rect) {
							r.W *= float32(min(100, max(0, v.value))) / 100
							if r.W > 0 {
								p.Fill(r, fg, 1.5)
							}
						})
					})
				}
			})
		}
		if trial.Pick > 0 {
			metrics(fmt.Sprintf("A  %02d", trial.A), trial.Grades[0], trial.Pick == trial.A)
			metrics(fmt.Sprintf("B  %02d", trial.B), trial.Grades[1], trial.Pick == trial.B)
		}
		if trial.Pick == 0 || q.Assembled {
			metrics("MP4", q, true)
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
	})
}

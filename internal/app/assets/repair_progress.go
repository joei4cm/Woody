package assets

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

const RepairNotice = "发现问题后，原执行成员可在原权限内返修最多两轮。每轮运行项目测试，再由原审查成员复核脱敏差异，可能计费。不会自动验收。"

var repairStop = Icon("stop")

// The same compact status strip follows the user across task transitions.
// No progress animation runs when stopped or when reduced motion is enabled.
func RepairProgress(c *ui.Context, p *link.RepairLoop, touch bool, stop func()) {
	t := c.Theme()
	col := t.Accent
	label := locale.T(c, "自动返修")
	if !p.Active {
		label = locale.T(c, p.Reason)
		col = t.TextMuted
		if p.Reason == "等待人工验收" {
			col = t.Success
		}
	} else if p.Stopping {
		label = locale.T(c, "正在安全停止…")
	}
	ui.Column(c).Radius(10).Padding(8, 12).Gap(5).Background(col.Alpha(.055)).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d/%d", p.Round, link.MaxRepairs)).FontFeatures("tnum").FontSize(11).TextColor(col).Bold()
					Change(c, ui.Text(c, label).Grow(1).Basis(0).FontSize(13).FontWeight(600).TextColor(col), label)
				})
				names := p.Writer + "  ·  " + p.Reviewer
				if p.Found > 0 && !p.Active {
					names += fmt.Sprintf("   %d → %d", p.Found, p.Remaining)
				}
				ui.Text(c, names).SingleLine().FontSize(12).TextColor(t.TextMuted)
			})
			if p.Active {
				size := float32(32)
				if touch {
					size = 48
				}
				name := locale.T(c, "停止返修")
				b := Control(c).Size(size, size).Label(name).Tooltip(name).Disabled(p.Stopping).Radius(8).Background(t.Surface).Center()
				b.Children(func() { PressIcon(c, b, repairStop).TextColor(t.Danger) })
				if b.Clicked() {
					stop()
				}
			}
		})
		if !p.Active {
			return
		}
		ui.Row(c).Gap(5).Children(func() {
			for _, s := range []struct{ stage, title string }{{"edit", "继续修改"}, {"test", "验证"}, {"review", "独立复核"}} {
				active := s.stage == p.Stage
				color := t.TextMuted
				if active {
					color = t.Accent
				}
				ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
					Change(c, ui.Text(c, locale.T(c, s.title)).FontSize(12).TextColor(color), active)
					if active && !p.Stopping {
						Activity(c, color)
					} else {
						ui.Box(c).Height(3).Radius(2).Background(t.Border)
					}
				})
			}
		})
	})
}

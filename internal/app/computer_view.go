package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/computer"
	"woody/internal/locale"
	"woody/internal/windowframe"
)

func (m *Model) computerView(c *ui.Context, p paint) {
	s := &m.computer
	tr := func(k string) string { return locale.T(c, k) }
	w, h := c.Size()
	windowframe.Header(c, m.currentDensity().headerHeight(), 12).AlignItems(ui.Center).Gap(8).Children(func() {
		if glyph(c, p, iconBack, tr("返回"), tr("返回"), false, false, true) || len(m.permissions) == 0 && pressedOnce(c, 0, ui.KeyEscape) {
			m.stopComputer()
			return
		}
		brandMark(c, 24)
		ui.Text(c, "Computer Use").FontSize(14).FontWeight(600)
		ui.Spacer(c)
		if s.cancel != nil {
			assets.Activity(c, p.brand)
		}
		ui.Text(c, fmt.Sprintf("%s  %02d", tr("步骤"), s.steps)).FontSize(13).TextColor(p.ink2)
	})
	if !s.open {
		return
	}
	preview := func() {
		surface := ui.Box(c).Height(max(265, min(h-105, w*.6))).Radius(13).Clip().Background(p.subtle).Border(1, p.line)
		if s.picture == nil {
			surface.Center().Children(func() {
				ui.Column(c).Center().Gap(12).Padding(24).Children(func() {
					assets.Heading(c, iconResident).TextColor(p.brand)
					ui.Text(c, tr("截取前台窗口")).FontWeight(600).FontSize(16)
					ui.Text(c, tr("倒计时内切换到目标窗口")).FontSize(13).TextColor(p.ink2)
				})
			})
			return
		}
		surface.Children(func() { ui.Image(c, s.picture).Fill().Fit(ui.Contain) })
		f := s.frame
		r := surface.Bounds()
		scale := min(r.W/float32(f.Width), r.H/float32(f.Height))
		ox, oy := (r.W-scale*float32(f.Width))/2, (r.H-scale*float32(f.Height))/2
		if s.cancel == nil && surface.Clicked() && scale > 0 {
			px, py, over := surface.PointerPosition()
			if over && px >= ox && py >= oy {
				x, y := int((px-ox)/scale), int((py-oy)/scale)
				if x < f.Width && y < f.Height {
					if s.limit > 0 {
						s.pin(computer.Target{X: x, Y: y})
					} else {
						s.action = computer.Action{Kind: "click", X: &x, Y: &y, Reason: tr("手动选择")}
					}
					s.problem = ""
				}
			}
		}
		pins := s.pins
		if a := s.action; a.X != nil {
			pins = []computer.Target{{X: *a.X, Y: *a.Y}}
		}
		surface.DrawOver(func(g *ui.Painter, b ui.Rect) {
			for _, point := range pins {
				x, y := b.X+ox+(float32(point.X)+.5)*scale, b.Y+oy+(float32(point.Y)+.5)*scale
				g.Stroke(ui.Rect{X: x - 13, Y: y - 13, W: 26, H: 26}, ui.RGBA(255, 255, 255, .95), 13, 5)
				g.Stroke(ui.Rect{X: x - 13, Y: y - 13, W: 26, H: 26}, p.brand, 13, 3)
				g.Fill(ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}, p.brand, 3)
			}
		})
	}
	panel := func() {
		ui.Column(c).Gap(12).Padding(14).Background(p.canvas).Radius(12).Border(1, p.line).Children(func() {
			if s.picture != nil && s.cancel == nil && s.action.Kind == "" {
				ui.Row(c).Height(32).Children(func() {
					choose(c, fmt.Sprint(s.limit), []option{{"0", tr("单步控制")}, {"3", tr("自主执行") + " · 3"}, {"6", tr("自主执行") + " · 6"}}, func(v string) { s.guidedSession = guidedSession{limit: map[string]int{"3": 3, "6": 6}[v]} })
				})
			} else if s.limit > 0 {
				ui.Text(c, fmt.Sprintf("%s   %d / %d", tr("自主执行"), s.completed, s.limit)).FontWeight(600)
				assets.StepTrack(c, s.completed, s.limit, true)
			} else {
				ui.Text(c, tr("单步控制")).FontSize(15).FontWeight(600)
			}
			if s.limit > 0 {
				ui.Text(c, tr("每步发送窗口给所选模型。可滚动，每个标记只点一次，输入需确认。")).FontSize(13).LineHeight(1.45).TextColor(p.ink2)
				if s.cancel == nil {
					ui.Text(c, fmt.Sprintf("%s  ·  %d / %d", tr("点击画面选择位置"), len(s.pins), s.limit)).TextColor(p.brand).FontSize(12)
				}
			} else {
				ui.Text(c, tr("先在本机预览。仅确认发送后，视觉模型才会收到窗口图像和目标。")).FontSize(13).LineHeight(1.45).TextColor(p.ink2)
			}
			if len(s.trace) > 0 {
				for i, entry := range s.trace {
					ui.Text(c, fmt.Sprintf("✓ %02d   %s", i+1, entry)).SingleLine().Tooltip(entry).FontSize(12).TextColor(p.ink2)
				}
			}
			if s.problem != "" {
				ui.Text(c, tr(s.problem)).FontSize(13).TextColor(p.red)
			}
			if s.cancel != nil {
				msg := tr("执行中")
				if remain := time.Until(s.until); remain > 0 {
					msg = fmt.Sprintf("%02d  ·  %s", int(math.Ceil(remain.Seconds())), tr("倒计时内切换到目标窗口"))
					c.After(200 * time.Millisecond)
				}
				ui.Text(c, msg).FontSize(14).TextColor(p.brand)
				m.actionButton(c, p, tr("停止"), iconStop, true, false, func() { goal, member := s.goal, s.member; m.openComputer(); s.goal, s.member = goal, member })
				return
			}
			m.actionButton(c, p, tr("截取前台窗口")+"  ·  5s", iconScan, s.picture == nil, false, func() { m.computerStep("observe", 5*time.Second) })
			if s.picture != nil {
				ui.Text(c, fmt.Sprintf("%d × %d  ·  %s", s.frame.Width, s.frame.Height, tr("点击画面选择位置"))).FontSize(12).TextColor(p.ink2)
			}
			ui.Box(c).Height(1).Background(p.line)
			if a := s.action; a.Kind != "" {
				kind := map[string]string{"click": "单击", "up": "向上滚动", "down": "向下滚动", "type": "输入文字", "done": "已停止"}[a.Kind]
				label := tr(kind)
				if a.X != nil {
					label += fmt.Sprintf("  ·  %d, %d", *a.X, *a.Y)
				}
				ui.Text(c, label).FontWeight(600).TextColor(p.brand)
				ui.Text(c, a.Reason).FontSize(14).LineHeight(1.45)
				if a.Text != "" {
					ui.Text(c, fmt.Sprintf("%q", a.Text)).FontSize(14).Padding(8).Background(p.subtle).Radius(6)
				}
				if a.Kind != "done" {
					ui.Text(c, tr("仅执行这一步，随后重新截取窗口。")).FontSize(12).TextColor(p.ink2)
					m.actionButton(c, p, tr("确认执行")+"  ·  5s", iconPlay, true, false, func() { m.computerStep("act", 5*time.Second) })
				}
				m.actionButton(c, p, tr("返回"), iconBack, false, false, func() { s.action = computer.Action{} })
				return
			}
			ui.TextAreaBase(c.Key("computer-goal"), &s.goal).Label(tr("操作目标")).Height(96).Placeholder(tr("操作目标")).FontSize(14).Padding(10).Background(p.subtle).Radius(8)
			opts := []option{{"", tr("选择模型")}}
			current := ""
			for _, a := range m.own {
				if a.ExecKind == "cli" || a.Disabled || a.Connection().Engine != "" {
					continue
				}
				id := "provider:" + a.ID
				if id == s.member {
					current = id
				}
				opts = append(opts, option{id, m.agentDisplayName(id) + "  ·  " + a.ModelID})
			}
			ui.Row(c).Height(32).Children(func() { choose(c, current, opts, func(v string) { s.member = v }) })
			a, ok := m.computerAgent()
			if !ok {
				ui.Text(c, tr("请先绑定模型")).FontSize(12).TextColor(p.ink2)
			} else {
				ui.Text(c, a.Connection().Base).FontSize(12).TextColor(p.ink2).Selectable()
			}
			valid := strings.TrimSpace(s.goal) != "" && len(s.goal) <= 3000 && scrub(s.goal) == s.goal
			if s.goal != "" && !valid {
				ui.Text(c, tr("请缩短内容并移除凭据")).FontSize(12).TextColor(p.red)
			}
			if s.limit > 0 {
				expired := time.Since(s.frame.At) > 2*time.Minute
				if expired {
					ui.Text(c, tr("请检查目标窗口后重新截取")).TextColor(p.red).FontSize(12)
				}
				m.actionButton(c, p, fmt.Sprintf("%s · %d · 5s", tr("自主执行"), s.limit), iconPlay, true, !ok || !valid || expired, func() { m.guide(5 * time.Second) })
				return
			}
			m.actionButton(c, p, tr("发送画面并建议下一步"), iconAgentWoody, true, !ok || !valid || s.picture == nil, func() { m.computerStep("plan", 0) })
		})
	}
	ui.Scroll(c).Grow(1).Children(func() {
		if w >= 880 {
			ui.Row(c).Padding(14).Gap(16).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Children(preview)
				ui.Column(c).Width(min(365, w*.34)).Children(panel)
			})
		} else {
			ui.Column(c).Padding(12).Gap(12).Children(func() { preview(); panel() })
		}
	})
}

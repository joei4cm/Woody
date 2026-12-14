package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
)

var iconDuplicate = strokeIcon(`<rect x="8" y="8" width="12" height="13" rx="2"/><path d="M15 5V4a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2"/>`)

func (m *Model) currentModelButton(c *ui.Context, p paint) {
	cfg, cli := m.chatModel()
	if m.selectedID == "" || cli == "fake" {
		return
	}
	id := cfg.ModelID
	if cli != "" {
		id = cfg.CLIModel
		if id == "" {
			id = cli
		}
	}
	if id == "" {
		id = "配置接入"
	}
	read := m.thread().mode != executeMode
	if !read && cfg.ID == "" {
		ui.Text(c, id).TextColor(p.ink2).FontSize(12)
		return
	}
	hint := "编辑成员接入"
	if read {
		hint = "切换私聊模型"
	}
	b := ui.ButtonBase(c).Label(hint).Tooltip(hint+" · "+id).Padding(0, 10).Height(30).Radius(9).AlignItems(ui.Center).Gap(6).Disabled(m.waiting != nil).Background(p.subtle)
	if b.Hovered() {
		b.Background(p.active)
	}
	b.Children(func() {
		ui.Text(c, limited(id, 24)).SingleLine().FontSize(12).TextColor(p.brand)
		ui.Icon(c, iconDown).FontSize(13).TextColor(p.brand)
	})
	if b.Clicked() {
		if read && !m.selectedBlocked() {
			m.pickSource(false)
		} else if cfg.ID != "" {
			m.loadEdit(cfg.ID)
			m.page = pageProvider
			m.settingsTab = 1
			m.palPane = true
		}
	}
}

func (m *Model) dialogue(c *ui.Context, p paint, st core.State, pad, h float32) {
	t := m.thread()
	if t.showLatest || t.follow && t.scroll.MaxY-t.scroll.Y < 44 {
		t.scroll.Y = math.MaxFloat32
	}
	t.follow, t.showLatest = false, false
	ui.Scroll(c).TrackScroll(&t.scroll).Grow(1).Children(func() {
		ui.Column(c).Padding(16, pad).Gap(18).Children(func() {
			start := max(0, len(t.turns)-6-t.older)
			if start > 0 {
				ui.Row(c).Center().Children(func() {
					m.actionButton(c, p, fmt.Sprintf("更早的对话 · %d", start), iconHistory, false, false, func() { t.older += 6 })
				})
			}
			for i := start; i < len(t.turns); i++ {
				item := t.turns[i]
				if m.historyOpen && !strings.Contains(strings.ToLower(item.Question+" "+item.Answer), strings.ToLower(strings.TrimSpace(m.query))) {
					continue
				}
				latest := i == len(t.turns)-1
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Grow(1)
					if glyph(c, p, iconRetry, "重新编辑", "将问题放回输入框", false, m.waiting != nil || strings.TrimSpace(m.draft) != "", latest) {
						m.draft = item.Question
						t.mode = askMode
						if item.Plan {
							t.mode = planMode
						}
						m.focusDraft = true
					}
					ui.Column(c).MaxWidth(530).Padding(12, 16).Radius(15).Background(p.active).Children(func() {
						ui.Text(c, item.Question).FontSize(14).Selectable()
					})
				})
				reply := ui.Column(c).Gap(8)
				reply.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						cfg, cli := m.selection()
						m.avatarBadge(c, p, cfg.AvatarID, m.selectedID, 26, avatarInitial(m.selectedTitle()), p.brand)
						ui.Text(c, m.selectedTitle()).FontSize(13).Bold().Grow(1).SingleLine()
						if item.Plan {
							pill(c, "方案", p.brand, p.active, p.active)
						}
						show := latest || reply.Hovered() || reply.FocusWithin()
						if glyph(c, p, iconDuplicate, "复制回答", "复制全文", false, false, show) {
							c.WriteClipboard(item.Answer)
						}
						m.messageActions(c, p, nil, post{ID: m.selectedID, Name: m.selectedTitle(), Text: item.Answer}, show)
						if (cli != "" || cfg.Route.Edit) && glyph(c, p, iconPlay, "转为执行", "转为可编辑的执行方案", false, m.waiting != nil, show) {
							m.useTurn(item)
						}
					})
					ui.Text(c, item.Answer).FontSize(15).Selectable()
					if latest && t.usage != "" {
						ui.Text(c, t.usage).TextColor(p.ink3).FontSize(11)
					}
				})
			}
			if m.waiting != nil {
				if t.stream != "" {
					ui.Text(c, t.stream).FontSize(15)
				}
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "正在回答…").TextColor(p.brand).Grow(1)
					m.actionButton(c, p, "停止请求", iconStop, false, false, m.waiting)
				})
			}
			m.composerNotices(c, p, st)
		})
	})
	ui.Column(c).Padding(8, pad, 14, pad).Gap(7).Children(func() {
		ui.Scroll(c).MaxHeight(min(215, h*.3)).Children(func() { ui.Column(c).Gap(6).Children(func() { m.modeRow(c, p) }) })
		m.editor(c, p, min(154, max(124, h*.2)))
	})
}

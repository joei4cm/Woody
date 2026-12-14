package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
)

func (m *Model) modeRow(c *ui.Context, p paint) {
	t := m.thread()
	_, cli := m.selection()
	textOnly := cli == ""
	if textOnly && t.mode == executeMode {
		t.mode = askMode
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		for i, label := range []string{"执行", "询问", "规划"} {
			mode := composeMode(i)
			if mode == executeMode && textOnly {
				continue
			}
			m.dispatchChip(c, p, label, t.mode == mode, func() {
				if m.waiting == nil {
					t.mode = mode
					m.toolError = ""
				}
			})
		}
		ui.Box(c).Grow(1)
		label := "@ 引用"
		if len(t.attachments) > 0 {
			label = fmt.Sprintf("@ 引用 %d", len(t.attachments))
		}
		m.actionButton(c, p, label, nil, false, m.waiting != nil, func() { m.pathInput = ""; m.contextError = ""; m.contextOpen = true })
		if len(t.turns) > 0 {
			m.actionButton(c, p, fmt.Sprintf("对话记录 %d", len(t.turns)), iconDM, false, false, func() { m.historyOpen = true })
		}
		if !textOnly {
			m.actionButton(c, p, "项目测试", iconTest, false, false, func() { m.editVerify = m.verify; m.verifyError = ""; m.testsOpen = true })
		}
	})
	if m.waiting != nil {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "等待只读答复…").Grow(1)
			m.actionButton(c, p, "停止请求", iconStop, false, false, m.waiting)
		})
	}
	if m.toolError != "" {
		ui.Text(c, m.toolError).TextColor(p.red).FontSize(13)
	}
	if len(t.attachments) > 0 {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for i, ref := range t.attachments {
				m.dispatchChip(c, p, ref.Label+" ×", false, func() { t.attachments = append(t.attachments[:i], t.attachments[i+1:]...) })
			}
		})
	}
	if n := len(t.turns); n > 0 {
		last := t.turns[n-1]
		ui.Column(c).Padding(14).Gap(8).Radius(12).Background(p.subtle).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if last.Plan {
					pill(c, "方案", p.brand, p.active, p.active)
				}
				ui.Text(c, last.Question).Bold().SingleLine().Grow(1)
				if !textOnly {
					m.actionButton(c, p, "转为执行", iconPlay, false, false, func() { m.useTurn(last) })
				} else {
					m.actionButton(c, p, "复制到草稿", iconPrompt, false, false, func() { m.appendDraft(last.Answer) })
				}
			})
			ui.Scroll(c).MaxHeight(138).Children(func() { ui.Text(c, last.Answer).FontSize(14) })
			if textOnly {
				ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
					for _, local := range m.agents {
						if selectable(local.Status) {
							m.dispatchChip(c, p, "交给 "+local.Name+" 核对", false, func() {
								if !m.canSwitchRepo() {
									return
								}
								m.SelectAgent(local.ID)
								m.useTurn(last)
							})
						}
					}
				})
			}
		})
	}
	if t.proposal != "" && t.mode == executeMode {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "执行方案 · 可编辑").Grow(1).Bold()
			m.actionButton(c, p, "移除方案", iconClose, false, false, func() { t.proposal = "" })
		})
		ui.TextArea(c, &t.proposal).Height(120)
	}
}
func (m *Model) useTurn(item turn) {
	t := m.thread()
	if strings.TrimSpace(m.draft) == "" {
		m.draft = item.Question
	}
	t.proposal = item.Answer
	t.mode = executeMode
	m.focusDraft = true
	m.historyOpen = false
}
func (m *Model) threadDialogs(c *ui.Context, p paint) {
	t := m.thread()
	ui.DialogBase(c, &m.historyOpen, func(back, panel ui.Element) {
		styleToolPanel(back, panel, p, 620)
		ui.Text(c, "对话记录 · "+m.selectedTitle()).Bold().FontSize(18)
		ui.Text(c, "按仓库和成员隔离，仅限本窗口。最近 6 轮会随下次请求发送。").FontSize(12).TextColor(p.ink2)
		ui.Scroll(c).MaxHeight(360).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				for i := len(t.turns) - 1; i >= 0; i-- {
					item := t.turns[i]
					ui.Text(c, item.Question).Bold().TextColor(p.brand)
					ui.Text(c, item.Answer)
					m.actionButton(c, p, "追加到输入框", iconPrompt, false, false, func() { m.appendDraft(item.Answer); m.historyOpen = false })
				}
			})
		})
		ui.Row(c).Gap(10).Children(func() {
			m.actionButton(c, p, "清空对话", nil, false, m.waiting != nil, func() { t.turns = nil; t.proposal = ""; m.historyOpen = false })
			ui.Box(c).Grow(1)
			m.actionButton(c, p, "关闭", nil, true, false, func() { m.historyOpen = false })
		})
	})
	ui.DialogBase(c, &m.contextOpen, func(back, panel ui.Element) {
		styleToolPanel(back, panel, p, 590)
		ui.Text(c, "引用上下文").Bold().FontSize(18)
		ui.Text(c, "引用内容会随请求发送。文件上限 16 KiB，目录仅发送名称列表。请勿添加敏感信息。").FontSize(13).TextColor(p.ink2)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleInput(c, &m.pathInput, m.currentDensity(), p).Placeholder("相对路径，如 internal/app/view.go").Grow(1)
			m.actionButton(c, p, "添加路径", iconPlus, true, false, func() {
				name := strings.TrimSpace(m.pathInput)
				if _, err := fileContext(m.repoPath, name); err != nil {
					m.contextError = err.Error()
					return
				}
				t.attach(core.ContextRef{Kind: "path", ID: name, Label: "@" + name})
				m.contextOpen = false
			})
		})
		if m.contextError != "" {
			ui.Text(c, m.contextError).FontSize(12).TextColor(p.red)
		}
		ui.Scroll(c).MaxHeight(284).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				sectionLabel(c, p, "成员资料")
				ui.Row(c).Gap(6).Wrap().Children(func() {
					add := func(id, name string) {
						m.dispatchChip(c, p, "@"+name, false, func() { t.attach(core.ContextRef{Kind: "member", ID: id, Label: "@" + name}); m.contextOpen = false })
					}
					for _, a := range m.own {
						add(a.ID, a.Name())
					}
					for _, a := range m.agents {
						add(a.ID, a.Name)
					}
				})
				sectionLabel(c, p, "本项目历史任务")
				for _, r := range m.projectTasks() {
					b := ui.ButtonBase(c).Height(32).Padding(0, 10).Radius(8).Background(p.subtle).AlignItems(ui.Center)
					b.Children(func() { ui.Text(c, r.Description).SingleLine().Grow(1); statusPill(c, p, r.Status) })
					if b.Clicked() {
						t.attach(core.ContextRef{Kind: "task", ID: r.ID, Label: "@任务 " + string([]rune(r.Description)[:min(14, len([]rune(r.Description)))])})
						m.contextOpen = false
					}
				}
			})
		})
		m.actionButton(c, p, "关闭", nil, false, false, func() { m.contextOpen = false })
	})
}

func styleToolPanel(back, panel ui.Element, p paint, width float32) {
	back.Background(ui.RGBA(10, 20, 36, .36))
	panel.Width(width).Padding(22).Radius(16).Gap(14).Background(p.elevated).Border(1, p.line).Shadow(0, 12, 42, 0, ui.RGBA(8, 12, 26, .18))
}

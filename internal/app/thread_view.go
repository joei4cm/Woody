package app

import (
	"fmt"
	"path/filepath"

	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
)

func (m *Model) editorTools(c *ui.Context, p paint) {
	t := m.thread()
	cfg, cli := m.selection()
	textOnly := cli == "" && !cfg.Route.Edit
	ui.Row(c).Grow(1).Gap(2).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			for i, label := range []string{locale.T(c, "执行"), locale.T(c, "询问"), locale.T(c, "规划")} {
				mode := composeMode(i)
				if mode == executeMode && textOnly && !m.loanAvailable() {
					continue
				}
				b := assets.Control(c).Label(label).Center().Gap(4).Height(24).Padding(0, 7).Radius(6).Disabled(m.waiting != nil)
				fg := assets.Selection(c, b, b, t.mode == mode)
				b.Children(func() {
					if t.mode == mode {
						assets.Inline(c, []*ui.SVG{iconPlay, iconDM, iconPlan}[i]).TextColor(fg)
					}
					ui.Text(c, label).FontSize(12).TextColor(fg)
				})
				if b.Clicked() && m.waiting == nil {
					t.mode = mode
					m.toolError = ""
				}
			}
		})
		if m.usingLoan() {
			ui.Box(c).Grow(1)
			if glyph(c, p, iconTest, locale.T(c, "项目测试"), locale.T(c, "项目测试"), false, m.waiting != nil, true) {
				m.editVerify = m.verify
				m.verifyError = ""
				m.testsOpen = true
			}
			return
		}
		if !m.modelInComposer(c) {
			ui.Box(c).Grow(1)
		} else {
			ui.Box(c).Width(1).Height(14).Background(p.line).MarginX(5)
		}
		if glyph(c, p, iconExtensions, locale.T(c, "项目扩展"), locale.T(c, "引用 Skill、提示词或 MCP 工具结果"), t.extraText != "", m.waiting != nil, true) {
			m.openExtensions()
		}
		label := locale.T(c, "@ 引用")
		if len(t.attachments) > 0 {
			label = fmt.Sprintf(locale.T(c, "@ 引用 %d"), len(t.attachments))
		}
		if glyph(c, p, iconAttach, label, locale.T(c, "引用文件、任务或成员"), false, m.waiting != nil, true) {
			m.pathInput = ""
			m.contextError = ""
			m.codingPanel = false
			m.repairCode = slices.ContainsFunc(t.attachments, func(r core.ContextRef) bool { return r.Kind == "repair" })
			m.contextOpen = true
		}
		label = locale.T(c, "对话记录")
		if len(t.turns) > 0 {
			label = fmt.Sprintf(locale.T(c, "对话记录 %d"), len(t.turns))
		} else if t.savedChat {
			label = locale.T(c, "已存会话")
		}
		if glyph(c, p, iconHistory, label, label, false, false, true) {
			m.openSaves(false)
		}
		if !textOnly && t.mode == executeMode && glyph(c, p, iconTest, locale.T(c, "项目测试"), locale.T(c, "项目测试"), false, false, true) {
			m.editVerify = m.verify
			m.verifyError = ""
			m.testsOpen = true
		}
	})
}

func (m *Model) composeContext(c *ui.Context, p paint) {
	t := m.thread()
	if len(t.held) > 0 {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			m.actionButton(c, p, locale.T(c, "切换草稿")+fmt.Sprintf(" · %d", len(t.held)), iconHistory, false, !m.canSwitchRepo(), m.rotateDraft)
			ui.Text(c, limited(t.held[0].text, 60)).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
		})
	}
	cfg, cli := m.selection()
	if cli == "" && !cfg.Route.Edit && t.mode == executeMode && !m.loanAvailable() {
		t.mode = askMode
	}
	if _, ok := m.activeWorkgroup(); ok && t.mode == executeMode {
		m.dispatchRow(c, p)
	}
	if t.extraText != "" {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, iconExtensions).TextColor(p.brand)
			note := locale.T(c, "下次私聊 · ")
			if t.mode == executeMode {
				note = locale.T(c, "已暂存 · 执行时不发送 · ")
			}
			ui.Text(c, note+t.extraName).SingleLine().Grow(1).TextColor(p.ink2).Tooltip(limited(t.extraText, 450))
			if glyph(c, p, iconClose, locale.T(c, "移除扩展资料"), locale.T(c, "移除扩展资料"), false, m.waiting != nil, true) {
				t.extraName, t.extraText = "", ""
			}
		})
	}
	if t.reply != "" && t.mode != executeMode {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, iconReply).TextColor(p.brand)
			ui.Text(c, t.reply).SingleLine().Grow(1).TextColor(p.ink2)
			if glyph(c, p, iconClose, locale.T(c, "取消回复"), locale.T(c, "取消回复"), false, false, true) {
				t.reply = ""
			}
		})
	}
	if t.savedReview && m.sessionState() == core.StateRepoOpen {
		ui.Row(c).Padding(8, 12).Radius(10).AlignItems(ui.Center).Background(p.subtle).Children(func() {
			ui.Text(c, locale.T(c, "本机有此成员的审查存档")).FontSize(13).Grow(1)
			m.actionButton(c, p, locale.T(c, "查看存档"), iconDiff, false, m.waiting != nil, func() { m.openSaves(true) })
		})
	}
	if _, ok := m.activeWorkgroup(); cfg.Route.Edit && t.mode == executeMode && !m.usingLoan() && (!ok || !m.dispatchWorkgroup) {
		hint := locale.T(c, "文件工具 · 仅可修改 @ 引用的现有文本文件，每个不超过 16 KiB。")
		if cli == "" && cfg.Route.Engine == "" {
			hint = locale.T(c, "引用上下文") + "  ·  @ / " + locale.T(c, "编码范围")
		}
		ui.Text(c, hint).FontSize(12).TextColor(p.amber)
	}
	if m.toolError != "" {
		ui.Text(c, locale.T(c, m.toolError)).TextColor(p.red).FontSize(13)
	}
	if len(t.attachments) > 0 {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			for i, ref := range t.attachments {
				m.dispatchChip(c, p, ref.Label+" ×", false, func() {
					t.attachments = slices.Delete(t.attachments, i, i+1)
					if ref.Kind == "scope" {
						t.attachments = slices.DeleteFunc(t.attachments, func(r core.ContextRef) bool { return r.Kind == "repair" })
					}
				})
			}
		})
	}
	if t.proposal != "" && t.mode == executeMode {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "执行方案 · 可编辑")).Grow(1).Bold()
			m.actionButton(c, p, locale.T(c, "移除方案"), iconClose, false, false, func() { t.proposal = "" })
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
	m.saveDialog(c, p, false)
	m.saveDialog(c, p, true)
	ui.DialogBase(c, &m.contextOpen, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		styleToolPanel(back, panel, p, 590)
		cfg, cli := m.selection()
		canCode := t.mode == executeMode && cli == "" && cfg.Route.Edit && cfg.Route.Engine == ""
		if canCode {
			ui.Row(c).Wrap().Gap(6).Children(func() {
				for i, key := range []string{"引用上下文", "编码范围"} {
					m.dispatchChip(c, p, locale.T(c, key), m.codingPanel == (i == 1), func() { m.codingPanel = i == 1; m.contextError = "" })
				}
			})
		} else {
			ui.Text(c, locale.T(c, "引用上下文")).Bold().FontSize(18)
		}
		if !canCode || !m.codingPanel {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
				m.actionButton(c, p, locale.T(c, "引用素材"), iconPalette, false, m.waiting != nil, func() {
					m.contextOpen = false
					m.stageMedia(nil, &t.input, "", "")
				})
				m.actionButton(c, p, locale.T(c, "媒体库"), iconHistory, false, m.waiting != nil, func() {
					m.contextOpen = false
					m.openCreative("")
					m.creative.mode = libraryMode
				})
				ui.Text(c, locale.T(c, "导入素材到本机媒体库")+" · PNG / JPEG / WebP / WAV").FontSize(12).TextColor(p.ink2)
			})
		}
		if canCode && m.codingPanel {
			ui.Text(c, locale.T(c, "输入文件或目录。允许模型检索和修改范围内的源码，目录内可新建和移动文件。最多 8 次模型调用。")).FontSize(13).TextColor(p.ink2)
			singleInput(c, &m.pathInput, m.currentDensity(), p).Placeholder("internal/app")
			enabled, lexical := languageSummary()
			ui.Column(c).Gap(4).Children(func() {
				if enabled != "" {
					ui.Text(c, locale.T(c, "已配置本地语言服务")+" · "+enabled).FontSize(12).TextColor(p.brand)
				}
				if lexical != "" {
					ui.Text(c, locale.T(c, "仅文本检索")+" · "+lexical).FontSize(12).TextColor(p.ink2)
				}
			})
			if m.contextError != "" {
				ui.Text(c, locale.T(c, m.contextError)).FontSize(12).TextColor(p.red)
			}
			if !m.verify.Skip {
				ui.Column(c).Gap(4).Padding(12).Radius(10).Background(p.subtle).Children(func() {
					ui.Checkbox(c, &m.repairCode, locale.T(c, "自动返修"))
					ui.Text(c, locale.T(c, "测试失败时发送输出摘录，最多自动返修两次")).FontSize(12).TextColor(p.ink2)
				})
			}
			ui.Row(c).Gap(8).Wrap().Children(func() {
				m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { m.contextOpen = false })
				ui.Box(c).Grow(1)
				m.actionButton(c, p, locale.T(c, "授权编码范围"), iconPlus, true, strings.TrimSpace(m.pathInput) == "", func() {
					name, err := newCodeGrant(m.repoPath, strings.TrimSpace(m.pathInput))
					if err != nil {
						m.contextError = err.Error()
						return
					}
					t.attach(core.ContextRef{Kind: "scope", ID: name, Label: "</> " + name})
					t.attachments = slices.DeleteFunc(t.attachments, func(r core.ContextRef) bool { return r.Kind == "repair" })
					if m.repairCode && !m.verify.Skip {
						t.attach(core.ContextRef{Kind: "repair", ID: "retry", Label: locale.T(c, "自动返修")})
					}
					m.repairCode = false
					m.contextOpen = false
				})
			})
			return
		}
		ui.Text(c, locale.T(c, "引用内容会随请求发送。文件上限 16 KiB，目录仅发送名称列表。请勿添加敏感信息。")).FontSize(13).TextColor(p.ink2)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			singleInput(c, &m.pathInput, m.currentDensity(), p).Placeholder(locale.T(c, "相对路径，如 internal/app/view.go")).Grow(1)
			m.actionButton(c, p, locale.T(c, "添加路径"), iconPlus, true, false, func() {
				name := filepath.ToSlash(strings.TrimSpace(m.pathInput))
				if _, err := fileContext(m.repoPath, name); err != nil {
					m.contextError = err.Error()
					return
				}
				t.attach(core.ContextRef{Kind: "path", ID: name, Label: "@" + name})
				m.contextOpen = false
			})
		})
		if m.contextError != "" {
			ui.Text(c, locale.T(c, m.contextError)).FontSize(12).TextColor(p.red)
		}
		ui.Scroll(c).MaxHeight(284).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				sectionLabel(c, p, locale.T(c, "成员资料"))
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
				sectionLabel(c, p, locale.T(c, "本项目历史任务"))
				for _, r := range m.projectTasks() {
					b := assets.Control(c).Height(32).Padding(0, 10).Radius(8).Background(p.subtle).AlignItems(ui.Center)
					b.Children(func() { ui.Text(c, r.Description).SingleLine().Grow(1); statusPill(c, p, r.Status) })
					if b.Clicked() {
						t.attach(core.ContextRef{Kind: "task", ID: r.ID, Label: locale.T(c, "@任务 ") + string([]rune(r.Description)[:min(14, len([]rune(r.Description)))])})
						m.contextOpen = false
					}
				}
			})
		})
		m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { m.contextOpen = false })
	})
}

func styleToolPanel(back, panel ui.Element, p paint, width float32) {
	back.Background(ui.RGBA(10, 20, 36, .28))
	panel.Width(width).Padding(18).Radius(12).Gap(12).Background(p.elevated).Border(1, p.line).Shadow(0, 9, 32, 0, ui.RGBA(8, 12, 26, .15))
}

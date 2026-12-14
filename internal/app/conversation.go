package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
)

func canCompose(st core.State) bool {
	switch st {
	case core.StateRepoOpen, core.StateTaskDraft, core.StateKept, core.StateReverted, core.StateFailed, core.StateCancelled:
		return true
	}
	return false
}

func (m *Model) composer(c *ui.Context, p paint) {
	st, task := m.sessionState(), m.session.Task()
	if m.demo != demoNone {
		st, task = m.demoTask()
	}
	editable := canCompose(st) && !m.session.ConflictGate() && m.demo == demoNone
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDM).FontSize(16).TextColor(p.brand)
		title := m.selectedTitle()
		if wg, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup {
			title = wg.Name
		}
		ui.Text(c, title).Bold().SingleLine().Grow(1)
		if task != nil {
			statusPill(c, p, string(st))
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(18, 16).Gap(12).Children(func() {
			if task != nil && st != core.StateTaskDraft {
				ui.Column(c).Padding(14).Radius(12).Background(p.subtle).Gap(7).Children(func() {
					sectionLabel(c, p, "我的请求")
					ui.Text(c, task.Description)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAgentLocal).FontSize(16).TextColor(p.brand)
					ui.Text(c, task.AgentRef.Name).FontSize(13).Bold().SingleLine().Grow(1)
					ui.Text(c, "执行成员").FontSize(11).TextColor(p.ink3)
				})
				phase := map[core.State]string{
					core.StatePlanning: "正在整理执行步骤。", core.StatePlanned: "计划已就绪。请核对步骤，确认后开始执行。", core.StateRunning: "正在执行计划，可以随时取消。", core.StateReviewing: "执行结束。请检查文件差异和测试结果。", core.StateCancelled: "任务已停止。", core.StateFailed: "任务未完成，请查看恢复说明。",
				}[st]
				if phase != "" {
					ui.Text(c, phase).TextColor(p.ink2).FontSize(13)
				}
			} else {
				ui.Text(c, "准备派发任务").FontSize(18).Bold()
				ui.Text(c, "描述目标、涉及的文件和验收条件。").FontSize(13).TextColor(p.ink2)
			}
			m.composerNotices(c, p, st)
			if m.selectedBlocked() && editable {
				ui.Text(c, "请先选择可用的执行成员。").TextColor(p.amber).FontSize(12)
			}
			m.recentTasks(c, p, task)
		})
	})
	if editable {
		ui.Column(c).Padding(12).Children(func() { m.editor(c, p, 148) })
	} else {
		m.footer(c, p, func() {
			ui.Icon(c, iconAgentLocal).FontSize(16).TextColor(p.brand)
			ui.Text(c, m.dispatchTargetLabel()).FontSize(12).SingleLine().TextColor(p.ink2).Grow(1)
		})
	}
}

func (m *Model) recentTasks(c *ui.Context, p paint, task *core.Task) {
	shown := 0
	for _, t := range m.projectTasks() {
		if task != nil && task.ID == t.ID {
			continue
		}
		if shown == 0 {
			ui.Box(c).Height(1).Background(p.line)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "最近任务").FontSize(14).Bold()
				ui.Box(c).Grow(1)
				b := ui.ButtonBase(c).Padding(2, 4)
				b.Children(func() { ui.Text(c, "查看全部 →").TextColor(p.brand).FontSize(12) })
				if b.Clicked() {
					m.showRecord("")
				}
			})
		}
		b := ui.ButtonBase(c).Gap(10).Height(40).Padding(0, 8).AlignItems(ui.Center).Radius(6).Tooltip(t.Description)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			if task == nil {
				ui.Icon(c, iconPlan).FontSize(16).TextColor(p.ink3)
			}
			ui.Text(c, t.Description).FontSize(13).SingleLine().Grow(1)
			if task == nil {
				ui.Text(c, m.owner(t)).Width(128).SingleLine().FontSize(12).TextColor(p.ink2)
				ui.Text(c, shortDate(t.UpdatedAt)).Width(106).Font(fontMono).FontSize(11).TextColor(p.ink3)
			}
			statusPill(c, p, t.Status)
		})
		if b.Clicked() {
			m.showRecord(t.ID)
		}
		shown++
		if shown == 4 {
			break
		}
	}
}

func (m *Model) showRecord(id string) {
	m.boardQuery, m.boardDetail, m.boardOpenOnly = "", id, false
	m.page = pageBoard
}

func (m *Model) dispatchRow(c *ui.Context, p paint) {
	ui.Row(c).Height(28).Gap(6).AlignItems(ui.Center).Children(func() {
		if m.thread().mode != executeMode {
			ui.Text(c, "私聊 · "+m.selectedTitle()).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			return
		}
		if wg, ok := m.activeWorkgroup(); ok {
			m.dispatchChip(c, p, "整组", m.dispatchWorkgroup, func() { m.dispatchWorkgroup = true })
			m.dispatchChip(c, p, "个人", !m.dispatchWorkgroup, func() { m.dispatchWorkgroup = false })
			if m.dispatchWorkgroup {
				ui.Text(c, wg.Name+"  /  "+m.selectedTitle()).FontSize(13).TextColor(p.ink2).SingleLine().Grow(1)
				return
			}
		}
		ui.Text(c, "执行 · "+m.selectedTitle()).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
	})
}

// Keep the prompt, recipient and shortcuts in one surface. During a run
// the editor gives way to the request summary and execution tools.
func (m *Model) readyView(c *ui.Context, p paint, st core.State) {
	w, h := c.Size()
	left, _ := m.paneWidths(w)
	pad := max(float32(20), (w-left-840)/2)
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconDM).FontSize(17).TextColor(p.brand)
		ui.Text(c, "任务工作台").Bold().Grow(1)
		m.currentModelButton(c, p)
		if _, ok := m.activeWorkgroup(); ok {
			if glyph(c, p, iconRelay, "自动接力", "工作组自动接力", false, !m.canSwitchRepo(), true) {
				m.openTeam()
				m.autoRoute()
			}
			if glyph(c, p, iconDM, "进入群聊", "进入群聊", false, !m.canSwitchRepo(), true) {
				m.inRoom = true
				m.groupRoom().reveal = true
			}
		}
		statusDot(c, p.greenDot)
		ui.Text(c, "仓库已就绪").FontSize(12).TextColor(p.ink2)
	})
	if len(m.thread().turns) > 0 || m.waiting != nil || m.thread().pending != "" {
		m.dialogue(c, p, st, pad, h)
		return
	}
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24, pad, 32, pad).Gap(16).Children(func() {
			title := "开始新任务"
			if st == core.StateTaskDraft {
				title = "修改任务描述"
			}
			t := m.thread()
			if cfg, cli := m.selection(); cli == "" && !cfg.Route.Edit && t.mode == executeMode {
				t.mode = askMode
			}
			caption := "先核对范围，确认后修改文件。"
			if t.mode == askMode {
				title, caption = "询问成员", "只发送对话与引用资料，不修改仓库。"
			} else if t.mode == planMode {
				title, caption = "规划任务", "只读生成方案，可以修改后再执行。"
			}
			if len(t.turns) == 0 {
				m.hero(c, p, title, caption)
			} else {
				ui.Text(c, caption).FontSize(13).TextColor(p.ink2)
			}
			m.modeRow(c, p)
			m.composerNotices(c, p, st)
			if m.selectedBlocked() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconUnverified).FontSize(16).TextColor(p.amber)
					ui.Text(c, "可以先写草稿。发送前请选择可用成员。").FontSize(13).Grow(1).TextColor(p.ink2)
					m.actionButton(c, p, "配置成员", iconSettings, false, false, func() { m.page = pageProvider })
				})
			}
			m.editor(c, p, min(200, max(156, h*.23)))
			if len(t.turns) == 0 {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "快速起草").FontSize(12).Bold().TextColor(p.ink2)
					for _, t := range []struct {
						title, body string
						icon        *ui.SVG
					}{
						{"补充测试", "为目标函数补充边界用例，覆盖异常输入，并运行相关测试。", iconTest},
						{"修复问题", "定位问题的根因，做最小修复，并添加对应的回归测试。", iconDiff},
						{"重构代码", "简化重复逻辑，保留公开接口和现有行为，运行测试验证。", iconBranch},
					} {
						b := ui.ButtonBase(c).Height(34).Padding(0, 13).Gap(6).Center().Radius(9).Border(1, p.line).Tooltip("追加到草稿 · " + t.body)
						if b.Hovered() {
							b.Background(p.subtle).Border(1, p.brand)
						}
						b.Children(func() {
							ui.Icon(c, t.icon).FontSize(16).TextColor(p.brand)
							ui.Text(c, t.title).FontSize(13).SingleLine()
						})
						if b.Clicked() {
							m.appendDraft(t.body)
							c.After(0)
						}
					}
				})
				ui.Column(c).Padding(6, 0).Gap(5).Children(func() { m.recentTasks(c, p, nil) })
			}
		})
	})
}

func (m *Model) editor(c *ui.Context, p paint, height float32) {
	box := ui.Column(c).Height(height).Padding(12, 16).Gap(6).Radius(19).Background(p.elevated).Border(1, p.lineStrong.Mix(p.line, .45)).Shadow(0, 4, 14, 0, ui.RGBA(15, 35, 60, .06))
	if box.FocusWithin() {
		box.Border(1, p.brand).FocusRingColor(p.focus)
	}
	box.Children(func() {
		hint := "描述工程目标、涉及的文件和验收条件…"
		switch m.thread().mode {
		case askMode:
			hint = "继续提问，或引用一条回答…"
		case planMode:
			hint = "说明需求与约束，生成可编辑的方案…"
		}
		if m.waiting != nil {
			hint = "可以先写下一条消息…"
		}
		area := ui.TextAreaBase(c, &m.draft).Grow(1).Padding(6, 2).FontSize(16).Placeholder(hint).Label("任务描述")
		if m.focusDraft {
			area.Focus()
			m.focusDraft = false
		}
		ui.Row(c).Height(40).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Children(func() { m.dispatchRow(c, p) })
			w, _ := c.Size()
			if w >= 900 && height >= 150 {
				ui.Text(c, "Ctrl Enter").FontSize(11).Font(fontMono).TextColor(p.ink3)
			}
			if m.waiting != nil {
				m.actionButton(c, p, "停止请求", iconStop, false, false, m.waiting)
				return
			}
			send := !m.overlayOpen() && !m.session.ConflictGate() && !m.selectedBlocked() && strings.TrimSpace(m.draft) != ""
			b := ui.ButtonBase(c).Label("发送任务").Height(36).Padding(0, 14).Gap(6).Radius(10).Center().Background(p.primaryBg).Disabled(!send)
			if b.Hovered() && send {
				b.Background(p.primaryHover)
			}
			b.Children(func() {
				label := "发送"
				if _, ok := m.activeWorkgroup(); ok && m.dispatchWorkgroup && m.thread().mode == executeMode {
					label = "拆分协作"
				}
				ui.Text(c, label).FontSize(13).Bold().TextColor(p.onPrimary)
				ui.Icon(c, iconSend).FontSize(16).TextColor(p.onPrimary)
			})
			if send && (b.Clicked() || c.Shortcut(ui.Cmd, ui.KeyEnter)) {
				m.submitMessage()
			}
		})
	})
}

func (m *Model) hero(c *ui.Context, p paint, title, caption string) {
	w, h := c.Size()
	left, dm := m.paneWidths(w)
	artW := min(float32(455), max(195, w-left-dm-276))
	height := min(float32(158), max(110, artW*144/420))
	if h < 740 {
		height = min(height, 128)
	}
	artW = min(artW, height*420/144)
	ui.Column(c).Height(height).Radius(16).Clip().Gradient(p.subtle, p.active, 15).Children(func() {
		ui.Image(c, m.appearance.landscape().art).Size(artW, artW*144/420).Absolute().Bottom(0).Right(0)
		ui.Row(c).Grow(1).Padding(0, 24).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(7).Children(func() {
				ui.Text(c, title).Bold().FontSize(25)
				ui.Text(c, caption).FontSize(13).TextColor(p.ink2)
			})
		})
	})
}

func (m *Model) plan(c *ui.Context, p paint, steps []string) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconPlan).FontSize(16).TextColor(p.brand)
		ui.Text(c, "执行计划").Bold().Grow(1)
		pill(c, "等待确认", p.amber, p.amberBg, p.amberBg)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		w, _ := c.Size()
		pad := float32(24)
		if m.focusMode {
			pad = max(24, (w-840)/2)
		}
		ui.Column(c).Padding(24, pad).Gap(20).Children(func() {
			m.hero(c, p, fmt.Sprintf("核对 %d 个步骤", len(steps)), "确认前不会修改文件")
			if m.demo == demoNone {
				ui.Text(c, "执行成员 · "+m.selectedTitle()+"   /   "+testLabel(m.verify)).Bold().FontSize(13)
				ui.Text(c, "工作目录 · "+m.repoPath).TextColor(p.ink2).FontSize(12)
				if task := m.session.Task(); task != nil && len(task.Source.ContextRefs) > 0 {
					var labels []string
					for _, ref := range task.Source.ContextRefs {
						labels = append(labels, ref.Label)
					}
					ui.Text(c, "引用 · "+strings.Join(labels, "  ")).FontSize(12).TextColor(p.ink2)
				}
				if m.batch != nil && m.batch.Relay {
					policy := "调用失败时停止。"
					if m.failover {
						policy = "箭头列出候补顺序。额度耗尽、限流或调用失败时，候补会收到本阶段资料，可能另计费。"
					}
					ui.Text(c, policy+"实现阶段可接收授权文件，复核可接收差异摘录。返修由 "+m.selectedTitle()+" 接手。").FontSize(13).TextColor(p.amber)
				} else if m.batch != nil && len(steps) > 2 {
					ui.Text(c, "子任务将在独立 Worktree 中执行，合并后统一测试并写入本地审查。后续返修由 "+m.selectedTitle()+" 接手。").TextColor(p.ink2).FontSize(13)
				}
				if t := m.thread(); !m.independentRun && t.proposal != "" {
					ui.Text(c, t.proposal)
				} else if m.selectedID != "fake" && m.batch == nil {
					hint := "以下为执行说明。具体文件由 CLI 决定，可返回草稿选择「规划」生成详细方案。"
					if cfg, _ := m.selection(); cfg.Route.Edit {
						hint = "确认后向 " + cfg.ProviderID + " 发送引用文件的最新内容，仅可在授权文件内精确替换。"
					}
					ui.Text(c, hint).TextColor(p.ink2).FontSize(13)
				}
				if m.conflictNote != "" {
					ui.Text(c, m.conflictNote).TextColor(p.red)
				}
			}
			if m.focusMode {
				task := m.session.Task()
				if m.demo != demoNone {
					_, task = m.demoTask()
				}
				if task != nil {
					ui.Text(c, task.Description).TextColor(p.ink2)
				}
			}
			ui.Column(c).Radius(14).Border(1, p.line).Padding(0, 16).Children(func() {
				for i, s := range steps {
					if i > 0 {
						ui.Box(c).Height(1).Background(p.line)
					}
					ui.Row(c).AlignItems(ui.Center).Padding(16, 0).Gap(14).Children(func() {
						ui.Box(c).Size(32, 32).Radius(10).Center().Background(p.subtle).Children(func() { ui.Text(c, fmt.Sprintf("%02d", i+1)).Font(fontMono).FontSize(13).TextColor(p.brand).Bold() })
						label := stepLabel(s)
						if s == "go-test" && m.demo == demoNone {
							label = testLabel(m.verify)
						}
						ui.Text(c, label).Grow(1)
					})
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				colorIcon(c, protectedColor, 20)
				ui.Text(c, "执行前会保存工作区快照。遇到同文件冲突时，Woody 会保留你的编辑并暂停重试。").Grow(1).FontSize(12).TextColor(p.ink2)
			})
		})
	})
	m.footer(c, p, func() {
		ui.Text(c, "Ctrl Enter").Font(fontMono).FontSize(12).TextColor(p.ink3).Grow(1)
		m.actionButton(c, p, "返回修改描述", iconRetry, false, false, m.BackToDraft)
		m.actionButton(c, p, "确认并执行", iconPlay, true, false, m.ConfirmPlan)
		if !m.overlayOpen() && c.Shortcut(ui.Cmd, ui.KeyEnter) {
			m.ConfirmPlan()
		}
	})
}

func (m *Model) appendDraft(text string) {
	if strings.TrimSpace(m.draft) != "" {
		m.draft += "\n"
	}
	m.draft += text
	m.focusDraft = true
}

func (m *Model) overlayOpen() bool {
	return m.sharing.open || m.blockRemoteDraft()
}

// The pairing panel may stay open while a device submits a task.
func (m *Model) blockRemoteDraft() bool {
	return m.otherModalOpen() || m.commandOpen || m.projectMenuOpen || m.newProjectOpen || m.newWorkgroupOpen || m.confirmKeep || m.confirmRevert || m.confirmDelete
}

func stepLabel(id string) string {
	switch id {
	case "edit":
		return "执行本次代码修改"
	case "edit-add":
		return "修改 add.go 中的运算逻辑"
	case "edit-test":
		return "在 add_test.go 中补充测试"
	case "go-test":
		return "运行 go test ."
	case "ask-provider":
		return "向配置的模型发送请求"
	case "started":
		return "进行中"
	case "done":
		return "已完成"
	case "failed":
		return "失败"
	default:
		return id
	}
}

func (m *Model) modalOpen() bool {
	return m.sharing.open || m.otherModalOpen()
}

func (m *Model) otherModalOpen() bool {
	return m.extensions != nil && m.extensions.open || m.picker != nil && m.picker.open || m.aside != nil || m.branchOpen || m.promptPreview || m.teamOpen || m.flowPreview != "" || m.reviewOpen || m.feedbackOpen || m.decisionOpen || m.themeOpen || m.contextOpen || m.testsOpen || m.historyOpen
}

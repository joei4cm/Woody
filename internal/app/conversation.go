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
		if wg, ok := m.currentWorkgroup(); ok && m.dispatchWorkgroup {
			title = wg.Name
		}
		ui.Text(c, title).Bold().SingleLine().Grow(1)
		if task != nil {
			statusPill(c, p, string(st))
		}
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(18, 16).Gap(16).Children(func() {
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
				ui.Text(c, "描述目标、涉及的文件和验收条件，或从右侧模板开始。").FontSize(13).TextColor(p.ink2)
			}
			m.composerNotices(c, p, st)
			if m.selectedBlocked() && editable {
				ui.Text(c, "请先选择可用的执行成员。").TextColor(p.amber).FontSize(12)
			}
			m.recentTasks(c, p, task)
		})
	})
	ui.Column(c).Height(174).MarginX(12).Padding(12, 12, 9, 12).Radius(14).Background(p.elevated).Border(1, p.control).Shadow(0, 2, 8, 0, ui.RGBA(15, 58, 46, .06)).Children(func() {
		if editable {
			m.dispatchRow(c, p)
		} else {
			ui.Row(c).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAgentLocal).FontSize(14).TextColor(p.brand)
				ui.Text(c, m.dispatchTargetLabel()).FontSize(12).SingleLine().Grow(1)
			})
		}
		if editable {
			area := ui.TextArea(c, &m.draft).Grow(1).Placeholder("描述这次想要的改动…").Border(0, p.line).Padding(6, 0).Background(p.elevated)
			if m.focusDraft {
				area.Focus()
				m.focusDraft = false
			}
		} else {
			hint := "当前任务结束后可发送新请求"
			if m.session.ConflictGate() || m.demo == demoConflict {
				hint = "请先解决文件冲突"
			} else if st == core.StatePlanned {
				hint = "如需调整，请先返回修改描述"
			}
			ui.Text(c, hint).FontSize(13).Padding(10, 0).TextColor(p.ink3).Grow(1)
		}
		ui.Row(c).Height(28).Gap(8).AlignItems(ui.Center).Children(func() {
			if editable {
				ui.Text(c, "Ctrl Enter  发送").FontSize(11).TextColor(p.ink3)
			} else {
				ui.Text(c, "草稿已锁定").FontSize(11).TextColor(p.ink3)
			}
			ui.Box(c).Grow(1)
			send := editable && !m.overlayOpen() && !m.selectedBlocked() && strings.TrimSpace(m.draft) != ""
			btn := ui.PrimaryButton(c, "").Size(30, 30).Radius(10).Label("发送任务").Disabled(!send)
			btn.Children(func() { ui.Icon(c, iconSend).FontSize(16).TextColor(p.onPrimary) })
			if send && (btn.Clicked() || c.Shortcut(ui.Cmd, ui.KeyEnter)) {
				m.SubmitDraft()
			}
		})
	})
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
				sectionLabel(c, p, "项目任务")
				ui.Box(c).Grow(1)
				b := ui.ButtonBase(c).Padding(2, 4)
				b.Children(func() { ui.Text(c, "查看全部 →").TextColor(p.brand).FontSize(12) })
				if b.Clicked() {
					m.showRecord("")
				}
			})
		}
		b := ui.ButtonBase(c).Gap(8).Padding(6, 4).AlignItems(ui.Center).Radius(6).Tooltip(t.Description)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Text(c, t.Description).FontSize(13).SingleLine().Grow(1)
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
		if wg, ok := m.currentWorkgroup(); ok {
			m.dispatchChip(c, p, "整组", m.dispatchWorkgroup, func() { m.dispatchWorkgroup = true })
			m.dispatchChip(c, p, "个人", !m.dispatchWorkgroup, func() { m.dispatchWorkgroup = false })
			if m.dispatchWorkgroup {
				ui.Text(c, wg.Name).FontSize(12).TextColor(p.ink2).Grow(1).SingleLine()
				return
			}
		}
		ui.Text(c, "执行 · "+m.selectedTitle()).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
	})
}

func (m *Model) readyView(c *ui.Context, p paint, st core.State) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconPlan).FontSize(16).TextColor(p.brand)
		ui.Text(c, "任务工作台").Bold().Grow(1)
		pill(c, "仓库已就绪", p.green, p.greenBg, p.greenBg)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24).Gap(16).Children(func() {
			hero(c, p, "开始新任务", "先生成计划，再确认执行")
			ui.Text(c, "从模板起草").Bold().FontSize(15)
			for _, t := range []struct {
				title, body string
				icon        *ui.SVG
			}{
				{"补充测试", "为目标函数补充边界用例，覆盖异常输入，并运行相关测试。", iconTest},
				{"修复问题", "定位问题的根因，做最小修复，并添加对应的回归测试。", iconDiff},
				{"重构代码", "简化重复逻辑，保留公开接口和现有行为，运行测试验证。", iconBranch},
			} {
				b := ui.ButtonBase(c).Gap(12).Padding(14).AlignItems(ui.Center).Radius(12).Border(1, p.line).Disabled(m.session.ConflictGate())
				if b.Hovered() {
					b.Background(p.hover).Border(1, p.brand)
				}
				b.Children(func() {
					ui.Box(c).Size(36, 36).Center().Radius(10).Background(p.subtle).Children(func() { ui.Icon(c, t.icon).FontSize(19).TextColor(p.brand) })
					ui.Column(c).Grow(1).Gap(4).Children(func() { ui.Text(c, t.title).Bold(); ui.Text(c, t.body).FontSize(12).TextColor(p.ink2) })
					ui.Text(c, "+").FontSize(18).TextColor(p.brand)
				})
				if b.Clicked() {
					m.appendDraft(t.body)
				}
			}
			ui.Text(c, "模板会追加到草稿，编辑后再发送。").TextColor(p.ink3).FontSize(12)
		})
	})
}

func hero(c *ui.Context, p paint, title, caption string) {
	ui.Column(c).Height(120).Padding(22, 20).Gap(6).Radius(14).Clip().Background(p.active).Children(func() {
		ui.Image(c, landscape).Size(280, 96).Absolute().Bottom(0).Right(0)
		ui.Text(c, title).Bold().FontSize(21)
		ui.Text(c, caption).FontSize(12).TextColor(p.ink2)
	})
}

func (m *Model) plan(c *ui.Context, p paint, steps []string) {
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconPlan).FontSize(16).TextColor(p.brand)
		ui.Text(c, "执行计划").Bold().Grow(1)
		pill(c, "等待确认", p.amber, p.amberBg, p.amberBg)
	})
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(24).Gap(20).Children(func() {
			hero(c, p, fmt.Sprintf("核对 %d 个步骤", len(steps)), "确认前不会修改文件")
			ui.Column(c).Radius(14).Border(1, p.line).Padding(0, 16).Children(func() {
				for i, s := range steps {
					if i > 0 {
						ui.Box(c).Height(1).Background(p.line)
					}
					ui.Row(c).AlignItems(ui.Center).Padding(16, 0).Gap(14).Children(func() {
						ui.Box(c).Size(32, 32).Radius(10).Center().Background(p.subtle).Children(func() { ui.Text(c, fmt.Sprintf("%02d", i+1)).Font(fontMono).FontSize(13).TextColor(p.brand).Bold() })
						ui.Text(c, stepLabel(s)).Grow(1)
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
	return m.commandOpen || m.projectMenuOpen || m.newProjectOpen || m.newWorkgroupOpen || m.confirmKeep || m.confirmRevert || m.confirmDelete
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

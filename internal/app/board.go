package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workspace"
)

func (m *Model) owner(t workspace.TaskRecord) string {
	if t.AssigneeKind == string(core.AssigneeWorkgroup) || t.WorkgroupID != "" {
		for _, w := range m.workgroups {
			if w.ID == t.WorkgroupID || w.ID == t.AssigneeID {
				return w.Name
			}
		}
		return "历史工作组"
	}
	if t.AssigneeID == "" {
		return "未指定成员"
	}
	return m.agentDisplayName(t.AssigneeID)
}

func (m *Model) boardPage(c *ui.Context, p paint) {
	tasks := boardRows(m.projectTasks())
	m.subHeader(c, p, false, func() {
		ui.Icon(c, iconBoard).FontSize(16).TextColor(p.brand)
		ui.Text(c, m.currentProjectName()+locale.T(c, " / 协作板")).Bold().SingleLine().Grow(1)
		if _, ok := m.activeWorkgroup(); ok && m.canSwitchRepo() {
			if glyph(c, p, iconFlow, locale.T(c, "协作画布"), locale.T(c, "在画布上规划协作"), false, false, true) {
				m.openTeam()
				if m.teamOpen {
					m.openFlow()
				}
			}
			m.actionButton(c, p, locale.T(c, "拆分任务"), iconPlus, false, false, m.openTeam)
		}
		if len(tasks) == 0 {
			return
		}
		singleInput(c, &m.boardQuery, m.currentDensity(), p).Width(216).Placeholder(locale.T(c, "搜索任务、成员或工作组"))
		m.dispatchChip(c, p, locale.T(c, "全部"), !m.boardOpenOnly, func() { m.boardOpenOnly = false })
		m.dispatchChip(c, p, locale.T(c, "未完成"), m.boardOpenOnly, func() { m.boardOpenOnly = true })
	})
	cols := make([][]workspace.TaskRecord, len(boardColumns))
	query := strings.ToLower(strings.TrimSpace(m.boardQuery))
	count := 0
	var detail *workspace.TaskRecord
	for _, t := range tasks {
		col := boardColumnOf(t.Status)
		if col < 0 || (m.boardOpenOnly && col >= 3) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(t.Description+" "+m.owner(t)), query) {
			continue
		}
		cols[col] = append(cols[col], t)
		if t.ID == m.boardDetail {
			detail = &t
		}
		count++
	}
	if detail == nil {
		m.boardDetail = ""
	}
	if count == 0 {
		ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
			ui.Icon(c, iconBoard).FontSize(32).TextColor(p.brand)
			if len(tasks) == 0 {
				ui.Text(c, locale.T(c, "当前项目还没有任务")).FontSize(18).Bold()
				ui.Text(c, locale.T(c, "在对话中派发第一个任务，回到这里查看进度。")).TextColor(p.ink2)
			} else {
				ui.Text(c, locale.T(c, "没有匹配的任务")).FontSize(18).Bold()
				m.actionButton(c, p, locale.T(c, "清除筛选"), iconRetry, false, false, func() { m.boardQuery = ""; m.boardOpenOnly = false })
			}
		})
	} else {
		ui.Row(c).Grow(1).Padding(10, 10).Gap(8).AlignItems(ui.Stretch).Children(func() {
			for i, col := range boardColumns {
				if m.boardOpenOnly && i >= 3 {
					continue
				}
				tone := []ui.Color{p.ink3, p.info, p.amberDot, p.brand, p.img}[i]
				ui.Column(c).Basis(0).Grow(1).Clip().Radius(8).Background(p.chrome).Children(func() {
					ui.Row(c).Padding(8, 9).Gap(7).AlignItems(ui.Center).Children(func() {
						statusDot(c, tone)
						ui.Text(c, col.label).FontSize(13).Bold().Grow(1)
						pill(c, fmt.Sprint(len(cols[i])), p.ink2, p.canvas, p.line)
					})
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Gap(6).Padding(0, 5, 8, 5).Children(func() {
							for _, t := range cols[i] {
								m.taskCard(c, p, t)
							}
							if len(cols[i]) == 0 {
								ui.Text(c, locale.T(c, "暂无任务")).TextAlign(ui.Center).Padding(16, 0).FontSize(12).TextColor(p.ink3)
							}
						})
					})
				})
			}
		})
	}
	if detail != nil {
		m.taskDetail(c, p, *detail)
	}
	m.footer(c, p, func() {
		ui.Text(c, fmt.Sprintf(locale.T(c, "显示 %d / %d  ·  协作子任务可并行"), count, len(tasks))).FontSize(12).TextColor(p.ink2).Grow(1)
		m.actionButton(c, p, locale.T(c, "返回对话"), iconDM, false, false, func() { m.page = pageDM })
	})
}

func (m *Model) taskCard(c *ui.Context, p paint, t workspace.TaskRecord) {
	b := ui.ButtonBase(c).Padding(9).Radius(7).Background(p.elevated).Border(1, p.line).Tooltip(t.Description)
	if b.Hovered() || m.boardDetail == t.ID {
		b.Border(1, p.brand)
	}
	b.Children(func() {
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Row(c).Children(func() { statusPill(c, p, t.Status) })
			ui.Text(c, t.Description).FontSize(13).Bold().MaxLines(3)
			ui.Box(c).Height(1).Background(p.line)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				name := m.owner(t)
				if t.WorkgroupID != "" {
					ui.Icon(c, iconBoard).FontSize(16).TextColor(p.brand)
				} else {
					cfg, _ := m.binding(t.AssigneeID)
					m.avatarBadge(c, p, cfg.AvatarID, t.AssigneeID, 20, avatarInitial(name), p.brand)
				}
				ui.Text(c, name).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			})
			if t.UpdatedAt != "" {
				p.fonts.Monospace(ui.Text(c, shortDate(t.UpdatedAt))).FontSize(11).TextColor(p.ink3)
			}
		})
	})
	if b.Clicked() {
		if m.boardDetail == t.ID {
			m.boardDetail = ""
		} else {
			m.boardDetail = t.ID
			m.panels().Output.Hidden = false
			m.saveLayout()
		}
	}
}

func (m *Model) taskDetail(c *ui.Context, p paint, t workspace.TaskRecord) {
	_, h := c.Size()
	bar := &m.panels().Output
	if bar.Hidden {
		return
	}
	size := bar.Extent(146, 100, h*.4)
	ui.Column(c).Height(size).Padding(12, 20).Gap(8).Background(p.subtle).Children(func() {
		bar.Grip(c, locale.T(c, "任务详情"), false, -1, size, 100, h*.4, m.saveLayout)
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "任务详情")).Bold()
			if len(t.Parts) > 0 && glyph(c, p, iconFlow, locale.T(c, "查看画布"), locale.T(c, "查看模块与执行状态"), false, false, true) {
				m.flowPreview = t.ID
			}
			statusPill(c, p, t.Status)
			ui.Text(c, m.owner(t)).TextColor(p.ink2).SingleLine().Grow(1)
			p.fonts.Monospace(ui.Text(c, shortDate(t.UpdatedAt))).FontSize(12).TextColor(p.ink3)

			if live := m.session.Task(); live != nil && (live.ID == t.ID || live.ID == t.ParentID) && !canCompose(m.sessionState()) {
				m.actionButton(c, p, locale.T(c, "回到当前任务"), iconDM, true, false, func() { m.page = pageDM })
			} else if canCompose(m.sessionState()) && !m.session.ConflictGate() && m.repoPath != "" {
				m.actionButton(c, p, locale.T(c, "追加到草稿"), iconPrompt, true, false, func() { m.appendDraft(t.Description); m.page = pageDM })
			}
			m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { m.boardDetail = "" })
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, t.Description).FontSize(15)
				if t.Note != "" {
					ui.Text(c, locale.T(c, "交接 · ")+t.Note).TextColor(p.ink2).FontSize(13)
				}
				if t.ParentID != "" {
					for _, r := range m.taskRecords {
						if r.ID == t.ParentID {
							ui.Text(c, locale.T(c, "总目标 · ")+r.Description).FontSize(12).TextColor(p.ink3)
							break
						}
					}
				}
			})
		})
	})
}

package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workspace"
)

func (m *Model) owner(t workspace.TaskRecord) string {
	return m.ownerLabel(nil, t)
}

func (m *Model) ownerLabel(c *ui.Context, t workspace.TaskRecord) string {
	fallback := func(label string) string {
		if c == nil {
			return label
		}
		return locale.T(c, label)
	}
	if t.AssigneeKind == string(core.AssigneeWorkgroup) || t.WorkgroupID != "" {
		for _, w := range m.workgroups {
			if w.ID == t.WorkgroupID || w.ID == t.AssigneeID {
				return w.Name
			}
		}
		return fallback("历史工作组")
	}
	if t.AssigneeID == "" {
		return fallback("未指定成员")
	}
	return m.agentDisplayName(t.AssigneeID)
}

func (m *Model) projectCrumb(c *ui.Context, p paint, title string) {
	name := m.currentProjectName()
	if m.demo == demoNone && m.repoPath != "" {
		b := assets.Control(c).Gap(6).Label(locale.T(c, "项目概览")).Tooltip(locale.T(c, "项目概览")).Height(32).Radius(6).Padding(0, 6).AlignItems(ui.Center).Shrink(1)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			assets.Symbol(c, iconRepo).TextColor(p.ink2)
			ui.Text(c, name).FontSize(13).TextColor(p.ink2).Shrink(1).MaxWidth(205).SingleLine()
		})
		if b.Clicked() {
			m.page = pageOverview
		}
		assets.Inline(c, iconForward).TextColor(p.ink3)
	}
	ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine().Grow(1)
}

// Failed attempts and blocked dependencies still need attention, even
// though an individual execution may have terminated.
func (m *Model) boardPage(c *ui.Context, p paint) {
	tasks := boardRows(m.projectTasks())
	w, _ := c.Size()
	panelHeader(c, p, func() {
		m.projectCrumb(c, p, locale.T(c, "协作板"))
		if len(tasks) > 0 {
			width := min(238, w*.215)
			full := locale.T(c, "搜索任务、成员或工作组")
			hint := full
			if length, _ := c.MeasureText(600, ui.Span{Text: full, Font: c.Theme().Font, Size: 13}); length+24 > width {
				hint = locale.T(c, "搜索任务或负责人")
			}
			singleInput(c, &m.boardQuery, m.currentDensity(), p).Width(width).FontSize(13).Placeholder(hint).Tooltip(full).Label(full)
			ui.Row(c).Padding(3).Gap(2).Background(p.chrome).Radius(7).Children(func() {
				for _, option := range []struct {
					key  string
					open bool
				}{{"全部", false}, {"未完成", true}} {
					label := locale.T(c, option.key)
					b := assets.Control(c).Height(26).Radius(5).Center().Padding(0, 10).Label(label)
					fg := p.ink2
					if m.boardOpenOnly == option.open {
						b.Background(p.canvas).Shadow(0, 1, 2, 0, p.ink.Alpha(.1))
						fg = p.brand
					} else if b.Hovered() {
						b.Background(p.hover)
					}
					b.Children(func() {
						ui.Text(c, label).TextColor(fg).FontSize(12).FontWeight(500).LetterSpacing(p.fonts.Spacing(label)).SingleLine()
					})
					if b.Clicked() {
						m.boardOpenOnly = option.open
					}
				}
			})
		}
		if _, ok := m.activeWorkgroup(); ok && m.canSwitchRepo() {
			if glyph(c, p, iconFlow, locale.T(c, "协作画布"), locale.T(c, "在画布上规划协作"), false, false, true) {
				m.openTeam()
				if m.teamOpen {
					m.openFlow()
				}
			}
			m.actionButton(c, p, locale.T(c, "拆分任务"), iconPlus, true, false, m.openTeam)
		}
	})
	cols := make([][]workspace.TaskRecord, len(boardColumns))
	query := assets.SearchTerms(m.boardQuery)
	count := 0
	var detail *workspace.TaskRecord
	for _, t := range tasks {
		col := boardColumnOf(t.Status)
		if col < 0 || (m.boardOpenOnly && boardColumns[col].closed) {
			continue
		}
		if !m.matchTask(c, query, t) {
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
	list := m.boardLayout == "list" || m.boardLayout == "" && (count < len(boardColumns) || w < 1080)
	if count == 0 {
		ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
			assets.BrandSeal(c, 52, brandMark)
			if len(tasks) == 0 {
				ui.Text(c, locale.T(c, "当前项目还没有任务")).FontSize(18).Bold()
				ui.Text(c, locale.T(c, "在对话中派发第一个任务，回到这里查看进度。")).TextColor(p.ink2)
				if m.demo == demoNone {
					ui.Row(c).Children(func() {
						m.actionButton(c, p, locale.T(c, "需求定义"), iconPrompt, true, false, func() {
							m.page = pageOverview
							if m.repoPath != "" {
								m.brief().tab = 0
							}
						})
					})
				}
			} else {
				ui.Text(c, locale.T(c, "没有匹配的任务")).FontSize(18).Bold()
				m.actionButton(c, p, locale.T(c, "清除筛选"), iconRetry, false, false, func() { m.boardQuery = ""; m.boardOpenOnly = false })
			}
		})
	} else if list {
		ui.Scroll(c).Grow(1).Children(func() {
			assets.Change(c, ui.Column(c).Padding(12, max(16, (w-920)/2)), list).Children(func() {
				for i, rows := range cols {
					if len(rows) > 0 {
						ui.Row(c).Gap(8).Margin(10, 4, 5, 4).AlignItems(ui.Center).Children(func() {
							statusDot(c, taskTone(p, i))
							ui.Text(c, locale.T(c, boardColumns[i].label)).FontSize(13).FontWeight(600)
							ui.Text(c, fmt.Sprint(len(rows))).FontSize(12).FontFeatures("tnum").TextColor(p.ink2)
							ui.Box(c).Height(1).Grow(1).Background(p.line)
						})
						m.activity(c, p, rows)
					}
				}
			})
		})
	} else {
		assets.Change(c, ui.Row(c), list).Grow(1).Padding(14).Gap(12).AlignItems(ui.Stretch).Children(func() {
			for i, col := range boardColumns {
				if m.boardOpenOnly && col.closed {
					continue
				}
				tone := taskTone(p, i)
				ui.Column(c).Basis(0).Grow(1).Clip().Radius(10).Background(p.chrome.Mix(tone, .024)).Children(func() {
					ui.Box(c).Height(3).Background(tone.Alpha(.76))
					ui.Row(c).Padding(12, 12).Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Text(c, locale.T(c, col.label)).FontSize(13).FontWeight(600).SingleLine().Grow(1)
						ui.Text(c, fmt.Sprint(len(cols[i]))).FontSize(12).TextColor(p.ink2).FontFeatures("tnum")
					})
					ui.Scroll(c).Grow(1).Children(func() {
						ui.Column(c).Gap(8).Padding(0, 7, 8, 7).Children(func() {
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
		if count > 0 {
			if list {
				m.actionButton(c, p, locale.T(c, "协作板"), iconBoard, false, false, func() { m.boardLayout = "columns" })
			} else {
				m.actionButton(c, p, locale.T(c, "任务列表"), iconPlan, false, false, func() { m.boardLayout = "list" })
			}
		}
		m.actionButton(c, p, locale.T(c, "返回对话"), iconDM, false, false, func() { m.page = pageDM })
	})
}

func (m *Model) taskCard(c *ui.Context, p paint, t workspace.TaskRecord) {
	width, _ := c.Size()
	b := assets.Control(c).Padding(12).Radius(8).Background(p.canvas).Border(1, p.line).Shadow(0, 1, 2, 0, p.ink.Alpha(.04)).Tooltip(t.Description).Label(t.Description)
	if b.Hovered() || m.boardDetail == t.ID {
		b.Border(1, p.brand)
	}
	b.Children(func() {
		ui.Column(c).Basis(0).Grow(1).Gap(12).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				statusPill(c, p, t.Status)
				ui.Box(c).Grow(1)
				if len(t.Parts) > 0 || t.ParentID != "" {
					assets.Inline(c, iconFlow).TextColor(p.ink2)
				}
			})
			ui.Text(c, t.Description).FontSize(14).FontWeight(500).LineHeight(1.42).MaxLines(3)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				name := m.ownerLabel(c, t)
				if t.WorkgroupID != "" {
					assets.Symbol(c, iconBoard).TextColor(p.brand)
				} else {
					cfg, _ := m.binding(t.AssigneeID)
					m.avatarBadge(c, p, cfg.AvatarID, t.AssigneeID, 20, avatarInitial(name), p.brand)
				}
				ui.Text(c, name).FontSize(12).TextColor(p.ink2).SingleLine().Basis(0).Grow(1)
				if t.UpdatedAt != "" && (width >= 960 || m.boardOpenOnly) {
					date := shortDate(t.UpdatedAt)
					if len(date) == 11 && date[5] == ' ' {
						date = date[:5]
					}
					ui.Text(c, date).Tooltip(t.UpdatedAt).FontSize(11).FontFeatures("tnum").TextColor(p.ink3).SingleLine()
				}
			})
		})
	})
	if b.Clicked() {
		m.toggleTask(t.ID)
	}
}

func (m *Model) toggleTask(id string) {
	if m.boardDetail == id {
		m.boardDetail = ""
		return
	}
	m.boardDetail = id
	m.panels().Output.Hidden = false
	m.saveLayout()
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
			if t.Issue > 0 {
				m.actionButton(c, p, fmt.Sprintf("Issue #%d", t.Issue), iconBranch, false, m.repoPath == "", func() { m.openPulls(); m.github.openNumber = t.Issue })
			}
			if len(t.Parts) > 0 && glyph(c, p, iconFlow, locale.T(c, "查看画布"), locale.T(c, "查看模块与执行状态"), false, false, true) {
				m.flowPreview = t.ID
			}
			statusPill(c, p, t.Status)
			ui.Text(c, m.ownerLabel(c, t)).TextColor(p.ink2).SingleLine().Grow(1)
			p.fonts.Monospace(ui.Text(c, shortDate(t.UpdatedAt))).FontSize(12).TextColor(p.ink3)

			if live := m.session.Task(); live != nil && (live.ID == t.ID || live.ID == t.ParentID) && !canCompose(m.sessionState()) {
				m.actionButton(c, p, locale.T(c, "回到当前任务"), iconDM, true, false, func() { m.page = pageDM })
			} else if canCompose(m.sessionState()) && !m.session.ConflictGate() && m.repoPath != "" {
				m.actionButton(c, p, locale.T(c, "追加到草稿"), iconPrompt, true, false, func() {
					m.appendDraft(t.Description)
					m.page = pageDM
					m.inRoom = false
					m.panels().Editor.Hidden = false
				})
			}
			m.actionButton(c, p, locale.T(c, "关闭"), nil, false, false, func() { m.boardDetail = "" })
		})
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				if t.Pull > 0 {
					ui.Row(c).Children(func() {
						m.actionButton(c, p, fmt.Sprintf("PR #%d", t.Pull), iconBranch, false, m.repoPath == "", func() { m.openPulls(); m.github.openPR = t.Pull })
					})
				}
				ui.Text(c, t.Description).FontSize(assets.ReadingSize(c, 15))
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

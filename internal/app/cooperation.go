package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/team"
	"woody/internal/workspace"
)

type cooperation struct {
	relayPlan
	roomTeam, independentRun bool
	teamOpen                 bool
	teamError, teamKey, goal string
	jobs                     []team.Job
	batch                    *team.Batch
	parts                    []workspace.Part
}

func (m *Model) teamMembers() []string {
	wg, _ := m.activeWorkgroup()
	var ids []string
	for _, id := range wg.MemberAgentIDs {
		if id == "" || id == "fake" && !m.fixture {
			continue
		}
		worker, ref := m.workerFor(id)
		if cfg, _ := m.binding(id); worker != nil && (ref.Kind == core.AgentLocalInstalled || cfg.Route.Edit && cfg.Ready() == nil) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *Model) openTeam() {
	wg, ok := m.activeWorkgroup()
	if !ok || !m.canSwitchRepo() || m.repoPath == "" {
		return
	}
	m.roomTeam = false
	m.relayPlan = relayPlan{}
	key := threadKey(m.repoPath, m.selectedID) + "\x00" + wg.ID
	m.teamError = ""
	if key != m.teamKey || m.goal != m.draft {
		m.teamKey, m.goal = key, m.draft
		m.jobs = nil
		m.splitGoal()
	}
	m.teamOpen = true
}

// Use line boundaries rather than guessing dependencies from prose. A
// single-line request leaves the follow-up blank for the user to assign.
func (m *Model) splitGoal() {
	m.jobs = nil
	for _, line := range strings.Split(m.goal, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			m.jobs = append(m.jobs, team.Job{Goal: line})
		}
	}
	if len(m.jobs) > team.MaxJobs {
		m.jobs = nil
		m.teamError = "超过 6 行，请手动整理为 2 至 6 项。"
	}
	for len(m.jobs) < 2 {
		m.jobs = append(m.jobs, team.Job{})
	}
	ids := m.teamMembers()
	if len(ids) > 0 {
		for i := range m.jobs {
			m.jobs[i].Member = ids[i%len(ids)]
		}
	}
}

func (m *Model) planTeam() {
	if !m.canSwitchRepo() || strings.TrimSpace(m.goal) == "" {
		m.teamError = "请先填写工作组目标"
		return
	}
	if cfg, leader := m.selection(); !m.roomTeam && !m.relay && ((leader == "" && !cfg.Route.Edit) || m.selectedBlocked()) {
		m.teamError = "请先在对话中选择一个可执行成员负责返修"
		return
	}
	ids := m.teamMembers()
	b := &team.Batch{}
	jobs := m.jobs
	if m.relay {
		if len(m.steps) == 0 {
			m.teamError = "请先生成接力方案"
			return
		}
		plan, e := m.relayReader(m.planner, false)
		if e != nil {
			m.teamError = e.Error()
			return
		}
		b.Jobs = append(b.Jobs, plan)
		jobs = m.steps
	}
	for _, item := range jobs {
		if !slices.Contains(ids, item.Member) {
			m.teamError = "请为每一项选择工作组内可执行的成员"
			return
		}
		item.Goal, item.Scope = strings.TrimSpace(item.Goal), strings.TrimSpace(item.Scope)
		if cfg, _ := m.binding(item.Member); cfg.Route.Edit {
			if _, err := editSource(m.repoPath, item.Scope); err != nil {
				m.teamError = "模型工具需要指定单个文件 · " + err.Error()
				return
			}
		}
		item.Worker, _ = m.workerFor(item.Member)
		item.Name = m.agentDisplayName(item.Member)
		item.After = slices.Clone(item.After)
		if m.relay {
			item.After = []int{len(b.Jobs) - 1}
			item.Name += " / " + m.harness(item.Member)
		}
		b.Jobs = append(b.Jobs, item)
	}
	if m.relay {
		review, e := m.relayReader(m.reviewer, true)
		if e != nil {
			m.teamError = e.Error()
			return
		}
		review.After = []int{len(b.Jobs) - 1}
		b.Jobs = append(b.Jobs, review)
	}
	if err := b.Validate(); err != nil {
		m.teamError = err.Error()
		return
	}
	b.Update = func(id string, i int, status, note string) {
		m.mu.Lock()
		if t := m.session.Task(); t != nil && t.ID == id && m.batch == b && i < len(m.parts) {
			m.parts[i].Status, m.parts[i].Note = status, scrub(note)
		}
		m.mu.Unlock()
		m.poke()
	}
	if m.roomTeam || m.relay {
		// Pick a participant only after validation, leaving private drafts intact.
		m.SelectAgent(jobs[0].Member)
	} else {
		m.draft = m.goal
		m.thread().mode = executeMode
	}
	m.dispatchWorkgroup = true
	m.inRoom = false
	m.teamOpen = false
	m.page = pageDM
	m.submitTo(b)
}

func (m *Model) recordParts(rec *workspace.TaskRecord) {
	for _, row := range m.taskRecords {
		if row.ID == rec.ID {
			rec.Parts = slices.Clone(row.Parts)
			break
		}
	}
	if m.batch != nil {
		if len(m.parts) == 0 {
			for _, j := range m.batch.Jobs {
				state := "planned"
				if len(j.After) > 0 {
					state = "waiting"
				}
				m.parts = append(m.parts, workspace.Part{Member: j.Member, Goal: scrub(j.Goal), Scope: scrub(j.Scope), After: j.After, Status: state})
			}
		}
		rec.Parts = slices.Clone(m.parts)
	}
	for i := range rec.Parts {
		part := &rec.Parts[i]
		switch core.State(rec.Status) {
		case core.StateTaskDraft:
			rec.Parts = nil
			return
		case core.StateFailed, core.StateCancelled:
			if part.Status != "failed" && part.Status != "blocked" {
				part.Status = "cancelled"
			}
		case core.StateKept, core.StateReverted:
			part.Status = rec.Status
		}
	}
}

func (m *Model) teamDialog(c *ui.Context, p paint) {
	if !m.teamOpen {
		return
	}
	ui.DialogBase(c, &m.teamOpen, func(back, panel ui.Element) {
		styleToolPanel(back, panel, p, 700)
		wg, _ := m.activeWorkgroup()
		ids := m.teamMembers()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconBoard).FontSize(18).TextColor(p.brand)
			ui.Text(c, "拆分协作 · "+wg.Name).Bold().FontSize(18).Grow(1).SingleLine()
			if tab(c, p, iconBoard, "手动分工", !m.relay) && m.relay {
				m.relay = false
				m.teamError = ""
				m.splitGoal()
			}
			if tab(c, p, iconRelay, "自动接力", m.relay) && !m.relay {
				m.autoRoute()
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			area := ui.TextArea(c, &m.goal).Height(64).Grow(1)
			if m.relay {
				area.Placeholder("输入工程目标，最多四行按顺序接力，更长的描述作为一项")
				if area.Changed() {
					m.autoRoute()
				}
				m.actionButton(c, p, "重新推荐", iconRetry, false, false, m.autoRoute)
				return
			}
			area.Placeholder("填写总目标，每行一个子任务")
			m.actionButton(c, p, "按行拆分", iconPlan, false, false, func() { m.teamError = ""; m.splitGoal() })
		})
		if m.relay {
			m.relayForm(c, p, ids)
			return
		}
		_, h := c.Size()
		ui.Scroll(c).MaxHeight(max(150, min(390, h-386))).Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				for i := range m.jobs {
					j := &m.jobs[i]
					ui.Column(c).Gap(9).Padding(12).Radius(12).Background(p.subtle).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("#%d", i+1)).Bold().TextColor(p.brand)
							singleInput(c, &j.Goal, m.currentDensity(), p).Placeholder("工作内容与验收条件").Grow(1)
							scopeHint := "限定文件或目录，可选"
							if cfg, _ := m.binding(j.Member); cfg.Route.Edit {
								scopeHint = "必填 · 单个现有文本文件"
							}
							singleInput(c, &j.Scope, m.currentDensity(), p).Placeholder(scopeHint).Width(200)
						})
						ui.Row(c).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
							ui.Text(c, "执行").FontSize(12).TextColor(p.ink2)
							if len(ids) > 0 {
								ui.Row(c).Width(195).Children(func() { m.memberSelect(c, &j.Member, ids) })
							}
							if i > 0 {
								ui.Text(c, "  前置").FontSize(12).TextColor(p.ink2)
								m.dispatchChip(c, p, "无", len(j.After) == 0, func() { j.After = nil })
								for d := 0; d < i; d++ {
									k := slices.Index(j.After, d)
									m.dispatchChip(c, p, fmt.Sprintf("依赖 #%d", d+1), k >= 0, func() {
										if k < 0 {
											j.After = append(j.After, d)
											slices.Sort(j.After)
										} else {
											j.After = slices.Delete(j.After, k, k+1)
										}
									})
								}
							}
						})
					})
				}
			})
		})
		hint := "成员从 HEAD 开始，收到总目标、方案及依赖交接，不共享私聊与附件。合并后统一测试。"
		if m.roomTeam {
			hint = "仅发送上方目标和分工。第一项的执行成员负责返修。核对后还需确认才会执行。"
		}
		if len(ids) == 0 {
			hint = "组内暂无可执行成员。请新建包含本机 CLI 或已启用文件工具的成员的工作组。"
		}
		ui.Text(c, hint).FontSize(12).TextColor(p.ink2)
		if m.teamError != "" {
			ui.Text(c, m.teamError).FontSize(13).TextColor(p.red)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			m.actionButton(c, p, "添加子任务", iconPlus, false, len(m.jobs) >= team.MaxJobs, func() {
				j := team.Job{}
				if len(ids) > 0 {
					j.Member = ids[len(m.jobs)%len(ids)]
				}
				m.jobs = append(m.jobs, j)
			})
			m.actionButton(c, p, "移除末项", nil, false, len(m.jobs) <= 2, func() { m.jobs = m.jobs[:len(m.jobs)-1] })
			ui.Box(c).Grow(1)
			m.actionButton(c, p, "取消", nil, false, false, func() { m.teamOpen = false })
			m.actionButton(c, p, "核对分工", iconPlan, true, len(ids) == 0, m.planTeam)
		})
	})
}

func boardRows(records []workspace.TaskRecord) []workspace.TaskRecord {
	var rows []workspace.TaskRecord
	for _, row := range records {
		rows = append(rows, row)
		for i, j := range row.Parts {
			sub := team.Job{Goal: j.Goal, Scope: j.Scope, After: j.After}
			rows = append(rows, workspace.TaskRecord{ParentID: row.ID, ID: fmt.Sprintf("%s/%d", row.ID, i+1), ProjectID: row.ProjectID, AssigneeID: j.Member, Description: sub.Label(i), Status: j.Status, UpdatedAt: row.UpdatedAt, Note: j.Note})
		}
	}
	return rows
}

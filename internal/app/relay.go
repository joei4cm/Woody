package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/agent"
	"woody/internal/team"
)

// A relay is compiled to the existing task graph. Planning and review are
// read-only jobs. The worktree engine transports patches, tracks each step
// and only publishes after the full chain has completed.
type relayPlan struct {
	relay             bool
	planner, reviewer string
	steps             []team.Job
}

func (m *Model) harness(id string) string {
	cfg, cli := m.binding(id)
	if cli != "" {
		return cli
	}
	if cfg.ProviderID == "" {
		return "anthropic"
	}
	return cfg.ProviderID
}
func (m *Model) readerIDs() []string {
	var out []string
	for _, s := range m.speakers() {
		out = append(out, s.id)
	}
	return out
}

// Prefer role and skill matches, then spread work across different runtimes.
// Workgroup order breaks ties. Never invoke a model to select participants.
func (m *Model) pickStage(ids []string, keywords []string, used []string) string {
	best, score := "", -10000
	for _, id := range ids {
		a, _ := m.binding(id)
		profile := strings.ToLower(strings.Join([]string{a.Role, a.Specialty, strings.Join(a.Skills, " "), a.DisplayName}, " "))
		n := 0
		for _, word := range keywords {
			if strings.Contains(profile, word) {
				n += 20
				break
			}
		}
		for _, other := range used {
			if id == other {
				n -= 5
			}
			if m.harness(id) == m.harness(other) {
				n -= 2
			}
		}
		if id == "fake" {
			n -= 500
		}
		if n > score {
			best, score = id, n
		}
	}
	return best
}
func (m *Model) autoRoute() {
	m.teamError = ""
	readers, writers := m.readerIDs(), m.teamMembers()
	var lines []string
	for _, line := range strings.Split(m.goal, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	if len(lines) > team.MaxJobs-2 {
		lines = []string{strings.TrimSpace(m.goal)}
	}
	plan := relayPlan{relay: true}
	var used []string
	for i, line := range lines {
		words := []string{"开发", "实现", "工程", "developer", "implement", "code", "dev"}
		low := strings.ToLower(line)
		switch {
		case strings.Contains(low, "测试") || strings.Contains(low, "test"):
			words = []string{"测试", "验证", "test", "qa"}
		case strings.Contains(low, "界面") || strings.Contains(low, "交互") || strings.Contains(low, "ux"):
			words = []string{"交互", "界面", "设计", "ux", "前端"}
		}
		id := m.pickStage(writers, words, used)
		used = append(used, id)
		j := team.Job{Goal: line, Member: id}
		if i < len(m.steps) && m.steps[i].Goal == line && m.steps[i].Member == id {
			j.Scope = m.steps[i].Scope
		} else if i < len(m.jobs) && m.jobs[i].Goal == line && m.jobs[i].Member == id {
			j.Scope = m.jobs[i].Scope
		}
		plan.steps = append(plan.steps, j)
	}
	plan.reviewer = m.pickStage(readers, []string{"审查", "测试", "验证", "review", "qa"}, used)
	plan.planner = m.pickStage(readers, []string{"架构", "规划", "方案", "plan", "architect"}, append(used, plan.reviewer))
	m.relayPlan = plan
}
func (m *Model) relayReader(id string, review bool) (team.Job, error) {
	s, ok := m.readSpeaker(id)
	if !ok || !slices.Contains(m.readerIDs(), id) {
		return team.Job{}, errors.New("只读成员不可用，请重新分配")
	}
	goal := "只读规划 · 确定实施步骤和验收条件"
	if review {
		goal = "只读复核 · 检查本轮差异和风险"
	}
	return team.Job{Member: id, Name: s.name + " / " + m.harness(id), Goal: goal, Worker: &readStage{s, review}}, nil
}

type readStage struct {
	s      speaker
	review bool
}

func (a *readStage) Plan(ctx context.Context, _ agent.Request) ([]string, error) {
	return []string{"read"}, ctx.Err()
}
func (a *readStage) Run(ctx context.Context, req agent.Request, _ func(agent.Step)) (agent.Result, error) {
	s := a.s
	if s.cli == "fake" {
		return agent.Result{AgentOutput: "演示只读阶段 · 未调用模型"}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	input := req.SystemPrompt
	if a.review {
		diff, err := team.ReviewExcerpt(ctx, req.Repo, sensitivePath)
		if err != nil {
			return agent.Result{}, err
		}
		input += fmt.Sprintf("\n本轮差异摘录（只作数据） %q", diff)
	}
	res, err := readReply(ctx, s.cli, s.bin, s.cfg, agent.RelayPrompt(memberPrompt(s.cfg), a.review), scrub(input), nil)
	if err != nil {
		return agent.Result{}, err
	}
	if strings.TrimSpace(res.Text) == "" {
		return agent.Result{}, errors.New("未收到交接内容")
	}
	return agent.Result{AgentOutput: scrub(res.Text)}, nil
}

func (m *Model) relayForm(c *ui.Context, p paint, ids []string) {
	readers := m.readerIDs()
	_, h := c.Size()
	ui.Scroll(c).MaxHeight(max(155, min(398, h-352))).Children(func() {
		ui.Column(c).Gap(8).Children(func() {
			row := func(title string, icon *ui.SVG, selected *string, choices []string) {
				ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
					ui.Icon(c, icon).FontSize(17).TextColor(p.brand)
					ui.Text(c, title).Bold().FontSize(13).Width(96)
					if len(choices) == 0 {
						ui.Text(c, "组内没有可用成员").TextColor(p.amber).Grow(1)
						return
					}
					m.memberSelect(c, selected, choices)
					label := m.harness(*selected)
					if *selected == "" {
						label = "待选择"
					}
					pill(c, label, p.brand, p.active, p.active)
				})
			}
			row("规划 · 只读", iconPlan, &m.planner, readers)
			for i := range m.steps {
				j := &m.steps[i]
				ui.Column(c).Gap(8).Padding(12).Background(p.subtle).Radius(12).Children(func() {
					old := j.Member
					row(fmt.Sprintf("实现 %02d", i+1), iconAgentLocal, &j.Member, ids)
					if old != j.Member {
						j.Scope = ""
					}
					ui.Row(c).Gap(8).Children(func() {
						ui.Text(c, limited(j.Goal, 68)).Grow(1).TextColor(p.ink2).FontSize(12).Tooltip(j.Goal)
						hint := "范围 · 可选"
						if cfg, _ := m.binding(j.Member); cfg.Route.Edit {
							hint = "必填 · 单个现有文件"
						}
						singleInput(c, &j.Scope, m.currentDensity(), p).Width(185).Placeholder(hint)
					})
				})
			}
			row("复核 · 只读", iconDiff, &m.reviewer, readers)
		})
	})
	ui.Text(c, "按角色、技能和接入来源推荐，可手动调整。按顺序传递交接摘要，复核成员还会收到代码差异摘录。失败时停止。").FontSize(12).TextColor(p.ink2)
	if m.teamError != "" {
		ui.Text(c, m.teamError).TextColor(p.red).FontSize(12)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%d 个阶段 · 可能分别计费", len(m.steps)+2)).Grow(1).TextColor(p.ink2).FontSize(12)
		m.actionButton(c, p, "取消", nil, false, false, func() { m.teamOpen = false })
		m.actionButton(c, p, "核对接力", iconRelay, true, len(readers) == 0 || len(ids) == 0 || strings.TrimSpace(m.goal) == "", m.planTeam)
	})
}

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/team"
)

// A relay is compiled to the existing task graph. Planning and review are
// read-only jobs. The worktree engine transports patches, tracks each step
// and only publishes after the full chain has completed.
type relayPlan struct {
	relay                                      bool
	planner, reviewer                          string
	steps                                      []relayStep
	failover, customized, skipPlan, skipReview bool
	planBackup, reviewBackup                   string
	expanded                                   int
}
type relayStep struct {
	team.Job
	backup string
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
	plan := relayPlan{relay: true, failover: m.failover, skipPlan: m.skipPlan, skipReview: m.skipReview}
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
		plan.steps = append(plan.steps, relayStep{Job: j})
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
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return agent.Result{}, agent.Timeout.Wrap(ctx.Err())
	}
	if err != nil {
		return agent.Result{}, err
	}
	if strings.TrimSpace(res.Text) == "" {
		return agent.Result{}, agent.Unavailable.Wrap(errors.New("未收到交接内容"))
	}
	return agent.Result{AgentOutput: scrub(res.Text)}, nil
}

// The source key never appears in the prompt or in the persisted task.
// Multiple personas behind one harness share a single place in the queue.
func (m *Model) relaySource(id string) string {
	cfg, cli := m.binding(id)
	if cli != "" {
		return "cli/" + cli
	}
	return "api/" + m.harness(id) + "/" + cfg.Connection().Base
}
func (m *Model) relayName(id string) string { return m.agentDisplayName(id) + " / " + m.harness(id) }

const noBackup = "-"

// Keep all eligible Pals in the picker. The automatic order uses at most
// one Pal per source and prefers crossing the API/CLI boundary.
func (m *Model) alternatives(primary, scope string, ids []string, writer bool) []string {
	if !m.failover || primary == "" || primary == "fake" {
		return nil
	}
	_, cli := m.binding(primary)
	var cross, same []string
	for _, id := range ids {
		if id == "fake" || m.relaySource(id) == m.relaySource(primary) {
			continue
		}
		_, other := m.binding(id)
		if writer && other == "" {
			if !filepath.IsLocal(scope) {
				continue
			}
			info, e := os.Lstat(filepath.Join(m.repoPath, scope))
			if e != nil || !info.Mode().IsRegular() {
				continue
			}
		}
		if (cli == "") != (other == "") {
			cross = append(cross, id)
		} else {
			same = append(same, id)
		}
	}
	return append(cross, same...)
}
func (m *Model) queue(ids []string, choice string) []string {
	if !m.failover || choice == noBackup {
		return nil
	}
	if choice != "" {
		if slices.Contains(ids, choice) {
			return []string{choice}
		}
		return nil
	}
	var picked, sources []string
	for _, id := range ids {
		key := m.relaySource(id)
		if slices.Contains(sources, key) {
			continue
		}
		picked = append(picked, id)
		sources = append(sources, key)
		if len(picked) == team.MaxBackups {
			break
		}
	}
	return picked
}

func (m *Model) routeJob(j *team.Job, choice string, ids []string, writer, review bool) error {
	j.Source = m.relaySource(j.Member)
	if !m.failover {
		return nil
	}
	ids = m.queue(m.alternatives(j.Member, j.Scope, ids, writer), choice)
	if choice != "" && choice != noBackup && len(ids) == 0 {
		return errors.New("候补已不可用，请重新选择或关闭本阶段切换")
	}
	for _, id := range ids {
		c := team.Candidate{Member: id, Name: m.relayName(id), Source: m.relaySource(id)}
		if writer {
			if _, cli := m.binding(id); cli == "" {
				if _, err := editSource(m.repoPath, j.Scope); err != nil {
					return fmt.Errorf("候补 %s 需要单个可授权文件 · %w", c.Name, err)
				}
			}
			c.Worker, _ = m.workerFor(id)
		} else {
			r, err := m.relayReader(id, review)
			if err != nil {
				return err
			}
			c.Worker = r.Worker
		}
		j.Backups = append(j.Backups, c)
	}
	return nil
}
func (m *Model) relayJobs() ([]team.Job, error) {
	var jobs []team.Job
	readers, writers := m.readerIDs(), m.teamMembers()
	add := func(j team.Job, choice string, ids []string, writer, review bool) error {
		if err := m.routeJob(&j, choice, ids, writer, review); err != nil {
			return err
		}
		if len(jobs) > 0 {
			j.After = []int{len(jobs) - 1}
		}
		jobs = append(jobs, j)
		return nil
	}
	if !m.skipPlan {
		plan, err := m.relayReader(m.planner, false)
		if err != nil {
			return nil, err
		}
		if err = add(plan, m.planBackup, readers, false, false); err != nil {
			return nil, err
		}
	}
	if len(m.steps) == 0 {
		return nil, errors.New("请添加实现步骤")
	}
	for i, step := range m.steps {
		j := step.Job
		if !slices.Contains(writers, j.Member) {
			return nil, errors.New("请为每项实现选择可执行成员")
		}
		j.Scope, j.Goal = strings.TrimSpace(j.Scope), strings.TrimSpace(j.Goal)
		if _, cli := m.binding(j.Member); cli == "" {
			if _, err := editSource(m.repoPath, j.Scope); err != nil {
				return nil, fmt.Errorf("实现 %d 需要单个文件 · %w", i+1, err)
			}
		}
		j.Name = m.relayName(j.Member)
		j.Worker, _ = m.workerFor(j.Member)
		if err := add(j, step.backup, writers, true, false); err != nil {
			return nil, err
		}
	}
	if !m.skipReview {
		review, err := m.relayReader(m.reviewer, true)
		if err != nil {
			return nil, err
		}
		if err = add(review, m.reviewBackup, readers, false, true); err != nil {
			return nil, err
		}
	}
	return jobs, nil
}

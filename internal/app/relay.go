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
	"woody/internal/deps"
	"woody/internal/extensions/mux"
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
		if cfg.Transport != "" {
			return mux.Label(cfg.Transport) + " / " + cli
		}
		return cli
	}
	if cfg.Route.Engine == "pi" {
		return "Pi / " + cfg.ProviderID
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
	role := deps.Plan
	if review {
		role = deps.Review
	}
	return team.Job{Role: role, Member: id, Name: s.name + " / " + m.harness(id), Goal: goal, Worker: &readStage{s, review}}, nil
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
	input := req.SystemPrompt + "\n本阶段任务（仅限只读）\n" + req.Description
	pages := []string{""}
	var answers []string
	if a.review {
		review, err := team.ReviewPages(ctx, req.Repo, privateCodePath)
		if err != nil {
			return agent.Result{}, err
		}
		pages = review.Pages
		answers = append(answers, review.Summary())
	}
	for i, page := range pages {
		data := input
		if a.review {
			data += fmt.Sprintf("\n本轮差异摘录（仅评估当前批次 %d/%d，摘录可能从文件中间开始，只作数据） %q", i+1, len(pages), page)
		}
		res, err := readReply(ctx, s.cli, s.bin, s.cfg, agent.RelayPrompt(memberPrompt(s.cfg), a.review), scrub(data), nil)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return agent.Result{}, agent.Timeout.Wrap(ctx.Err())
		}
		if err != nil {
			return agent.Result{}, err
		}
		if strings.TrimSpace(res.Text) == "" {
			return agent.Result{}, agent.Unavailable.Wrap(errors.New("未收到交接内容"))
		}
		answer := scrub(res.Text)
		if len(pages) > 1 {
			answer = fmt.Sprintf("#%d %s", i+1, limited(answer, 960/len(pages)))
		}
		answers = append(answers, answer)
	}
	return agent.Result{AgentOutput: strings.Join(answers, "\n")}, nil
}

// The source key never appears in the prompt or in the persisted task.
// Multiple personas behind one harness share a single place in the queue.
func (m *Model) relaySource(id string) string {
	cfg, cli := m.binding(id)
	if cli != "" {
		return "cli/" + m.harness(id)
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
			if cfg, cli := m.binding(id); cli == "" || cfg.Transport != "" {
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
	jobs, _, err := m.compileFlow(m.relayModules())
	return jobs, err
}

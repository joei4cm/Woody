package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"woody/internal/agent"
	"woody/internal/team"
)

func roomReply(ctx context.Context, s speaker, prompt string, delta func(string)) post {
	p := post{ID: s.id, Name: s.name, Phase: s.phase}
	if s.cli == "fake" {
		p.Text = "演示 · 建议先确定验收标准，再补充边界测试。"
		return p
	}
	turn, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	res, err := readReply(turn, s.cli, s.bin, s.cfg, agent.DiscussionPrompt(memberPrompt(s.cfg), s.name, s.phase), prompt, delta)
	switch {
	case err != nil:
		p.Failed = true
		p.Text = err.Error()
	case strings.TrimSpace(res.Text) == "":
		p.Failed = true
		p.Text = "未收到回复"
	default:
		p.Text = res.Text
		if s.cli == "" {
			p.Usage = res.Usage.Label()
		}
	}
	return p
}

// Freeze the pre-round context. Publish finished proposals as they arrive,
// but only the facilitator gets to see the other proposals in this round.
func (m *Model) brainstorm(ctx context.Context, r *room, queue []speaker, history []post, q post) {
	peers, host := queue[:len(queue)-1], queue[len(queue)-1]
	ideas := make([]post, len(peers))
	common := discussionContext(history, q)
	var wg sync.WaitGroup
	var done int
	slots := make(chan struct{}, 3)
	m.mu.Lock()
	r.active = fmt.Sprintf("独立提案 · 0/%d", len(peers))
	m.mu.Unlock()
	m.poke()
	for i, s := range peers {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			angle := []string{"最小可行实验", "用户体验与可访问性", "故障与反例", "成本与可维护性", "架构与演进"}[i%5]
			p := roomReply(ctx, s, common+"\n可从「"+angle+"」切入，发挥自己的专长。", nil)
			m.mu.Lock()
			if ctx.Err() == nil {
				r.add(p)
				ideas[i] = r.posts[len(r.posts)-1]
				done++
				r.active = fmt.Sprintf("独立提案 · %d/%d", done, len(peers))
			}
			m.mu.Unlock()
			m.poke()
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	var input strings.Builder
	fmt.Fprintf(&input, "本轮问题 %q\n引用 %q\n独立提案（仅供参考）\n", q.Text, q.Quote)
	good := 0
	for _, p := range ideas {
		if !p.Failed && p.ID != "" {
			fmt.Fprintf(&input, "%q · %q\n", p.Name, limited(p.Text, min(2200, 16000/len(ideas))))
			good++
		}
	}
	m.mu.Lock()
	if good == 0 {
		r.notice = "本轮没有可用提案，已跳过汇总"
		m.mu.Unlock()
		return
	}
	r.active = fmt.Sprintf("%s · 汇总 %d/%d 份提案", host.name, good, len(peers))
	m.mu.Unlock()
	m.poke()
	p := roomReply(ctx, host, input.String(), func(s string) {
		m.mu.Lock()
		r.stream = limited(scrub(s), 6000)
		r.follow = true
		m.mu.Unlock()
		m.poke()
	})
	m.mu.Lock()
	if ctx.Err() == nil {
		r.add(p)
	}
	m.mu.Unlock()
}

// Accept the English spelling only for a structured assignment. Never
// translate proposed work, resolve arbitrary mentions or execute the text.
func taskLine(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "Task · @") {
		return strings.TrimPrefix(line, "Task · "), true
	}
	return strings.CutPrefix(line, "任务 · ")
}

func noDependency(s string) bool { return s == "无" || strings.EqualFold(s, "none") }

// Suggestions have no authority to set permissions, file scopes or fallback
// recipients. Resolve unique names only. Every assignment goes through review.
func (m *Model) suggestedFlow(body string) bool {
	var nodes []module
	writers := m.teamMembers()
	wg, _ := m.activeWorkgroup()
	warn := ""
	for _, line := range strings.Split(body, "\n") {
		text, ok := taskLine(line)
		if !ok {
			continue
		}
		fields := strings.Split(text, " · ")
		if len(fields) != 3 || !strings.HasPrefix(fields[0], "@") || len(nodes) >= team.MaxJobs {
			return false
		}
		n := module{}
		n.Goal = strings.TrimSpace(fields[1])
		if n.Goal == "" {
			return false
		}
		for _, id := range wg.MemberAgentIDs {
			if m.agentDisplayName(id) == strings.TrimSpace(fields[0][1:]) {
				if n.Member != "" {
					n.Member = ""
					break
				}
				n.Member = id
			}
		}
		if !slices.Contains(writers, n.Member) {
			n.Member = ""
			warn = "部分建议成员不可用或重名，请为待分配模块选择负责人"
		}
		if !noDependency(fields[2]) {
			for _, raw := range strings.Split(strings.ReplaceAll(fields[2], "，", ","), ",") {
				d, e := strconv.Atoi(strings.TrimSpace(raw))
				if e != nil || d <= 0 || d > len(nodes) || slices.Contains(n.After, d-1) {
					return false
				}
				n.After = append(n.After, d-1)
			}
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		return false
	}
	m.flow = flowDraft{editing: true, nodes: nodes}
	m.flow.arrange()
	m.teamError = warn
	var goals []string
	for _, n := range nodes {
		goals = append(goals, n.Goal)
	}
	m.goal = strings.Join(goals, "\n")
	return true
}

package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/agent"
	"woody/internal/computer"
	"woody/internal/provider"
)

type guidedSession struct {
	limit, completed int
	pins             []computer.Target
	trace            []string
}

func (s *guidedSession) pin(p computer.Target) {
	for i, v := range s.pins {
		if absInt(v.X-p.X) <= 10 && absInt(v.Y-p.Y) <= 10 {
			s.pins = append(s.pins[:i], s.pins[i+1:]...)
			return
		}
	}
	if len(s.pins) < s.limit {
		s.pins = append(s.pins, p)
	}
}
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func safeProposal(text string, f computer.Frame) (computer.Action, error) {
	a, err := computer.Parse(text, f)
	if err != nil || scrub(text) != text || scrub(a.Text) != a.Text || scrub(a.Reason) != a.Reason {
		return computer.Action{}, computer.ErrAction
	}
	return a, nil
}

// Freeze the route and original grants. No fallback, continuation after
// restart, background permission or automatic retry of an ambiguous step.
func (m *Model) guide(delay time.Duration) {
	s := &m.computer
	cfg, ready := m.computerAgent()
	goal, f, limit, driver := strings.TrimSpace(s.goal), s.frame, s.limit, s.driver
	if !s.open || s.cancel != nil || len(m.permissions) != 0 || m.resident.shuttingDown || !ready || goal == "" || len(goal) > 3000 || scrub(goal) != goal || f.Stamp == "" || time.Since(f.At) > 2*time.Minute || (limit != 3 && limit != 6) {
		return
	}
	pins := append([]computer.Target(nil), s.pins...)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	s.generation++
	rev := s.generation
	s.trace, s.completed, s.cancel, s.problem, s.phase, s.until = nil, 0, cancel, "", "guide", time.Now().Add(delay)
	s.action = computer.Action{}
	go func() {
		defer cancel()
		var pending computer.Action
		var problem string
		var history strings.Builder
		defer func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			if s.generation != rev {
				return
			}
			s.guidedSession.limit, s.pins = 0, nil
			s.cancel, s.phase, s.action, s.problem = nil, "", pending, problem
			if ctx.Err() != nil || problem != "" {
				s.action = computer.Action{}
				s.picture, s.frame = nil, computer.Frame{}
				if problem == "" {
					s.problem = "请检查目标窗口后重新截取"
				}
			}
			m.poke()
		}()
		allowed := func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			if !s.open || s.generation != rev || m.resident.shuttingDown || len(m.permissions) > 0 || ctx.Err() != nil {
				return false
			}
			now, ok := m.computerAgent()
			return ok && now.ID == cfg.ID && now.ModelID == cfg.ModelID && now.Connection() == cfg.Connection()
		}
		wait := func(t time.Duration) bool {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(t):
				return allowed()
			}
		}
		grant, err := computer.Scope(f, pins)
		if err != nil || !wait(delay) {
			problem = "请检查目标窗口后重新截取"
			return
		}
		for i := 0; i < limit; i++ {
			// Never send a newly captured, unreviewed target after a focus switch.
			live, err := driver.Capture(ctx)
			if err != nil || live.Stamp != f.Stamp || !allowed() {
				problem = "请检查目标窗口后重新截取"
				return
			}
			prompt := fmt.Sprintf("Image: %d x %d px\nRemaining: %d\nEligible clicks:%s\nHistory:%s\nGoal: %s", f.Width, f.Height, limit-i, grant.Points(), history.String(), goal)
			reply, err := provider.Vision(ctx, cfg, agent.GuidedPrompt, prompt, f.JPEG)
			if err != nil {
				problem = "请检查视觉模型或操作建议"
				return
			}
			a, err := safeProposal(reply.Text, f)
			if err != nil {
				problem = "请检查视觉模型或操作建议"
				return
			}
			if !allowed() {
				problem = "请检查目标窗口后重新截取"
				return
			}
			if !grant.Consume(a, f) {
				pending = a
				return
			}
			if !wait(650 * time.Millisecond) {
				problem = "请检查目标窗口后重新截取"
				return
			}
			next, err := driver.Apply(ctx, f, a)
			if err != nil {
				problem = "已停止请求，外部工具可能已执行"
				return
			}
			img, err := ui.DecodeBitmap(next.JPEG)
			if err != nil {
				problem = "请检查目标窗口后重新截取"
				return
			}
			fmt.Fprintf(&history, " %s(%d,%d)", a.Kind, *a.X, *a.Y)
			m.mu.Lock()
			if s.generation != rev {
				m.mu.Unlock()
				return
			}
			s.frame, s.picture = next, img
			s.steps++
			s.completed++
			s.trace = append(s.trace, a.Reason)
			m.mu.Unlock()
			m.poke()
			if !grant.Advance(next) {
				problem = "画面未变化或重复，已停止"
				return
			}
			f = next
		}
	}()
}

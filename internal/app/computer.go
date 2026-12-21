package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/agent"
	"woody/internal/computer"
	"woody/internal/provider"
)

type computerSession struct {
	open                         bool
	member, goal, problem, phase string
	frame                        computer.Frame
	picture                      ui.ImageSource
	action                       computer.Action
	cancel                       context.CancelFunc
	until                        time.Time
	generation                   uint64
	steps                        int
	driver                       computer.Driver
}

// EndComputerUse also runs when the desktop stays resident in the tray.
func (m *Model) EndComputerUse() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopComputer()
}

func (m *Model) stopComputer() {
	s := &m.computer
	if s.cancel != nil {
		s.cancel()
	}
	*s = computerSession{generation: s.generation + 1}
}

func (m *Model) openComputer() {
	m.stopComputer()
	m.commandOpen, m.projectMenuOpen = false, false
	s := &m.computer
	s.open, s.member, s.driver = true, m.selectedID, computer.Native{}
	if m.page == pageResearch && m.research.current != nil {
		s.member = m.research.current.member
	}
}

func (m *Model) computerAgent() (provider.ConfiguredAgent, bool) {
	a, cli := m.binding(m.computer.member)
	return a, cli == "" && a.ID != "" && !a.Disabled && a.Ready() == nil && a.Connection().Engine == ""
}

// One action per explicit local approval. Never resend a new frame or
// retry an ambiguous input. Dismissing the surface invalidates callbacks.
func (m *Model) computerStep(phase string, delay time.Duration) {
	s := &m.computer
	if !s.open || s.cancel != nil || m.resident.shuttingDown || len(m.permissions) > 0 {
		return
	}
	cfg, ready := m.computerAgent()
	goal, frame, action, driver := strings.TrimSpace(s.goal), s.frame, s.action, s.driver
	switch phase {
	case "observe":
		s.picture, s.frame = nil, computer.Frame{}
	case "plan":
		if !ready || goal == "" || len(goal) > 3000 || scrub(goal) != goal || frame.Stamp == "" {
			return
		}
	case "act":
		if action.Kind == "" || action.Kind == "done" || frame.Stamp == "" {
			return
		}
	default:
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	s.generation++
	rev := s.generation
	s.until, s.phase, s.cancel, s.problem = time.Now().Add(delay), phase, cancel, ""
	s.action = computer.Action{}
	go func() {
		defer cancel()
		var result computer.Frame
		var proposed computer.Action
		var err error
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		m.mu.Lock()
		allowed := s.generation == rev && s.open && len(m.permissions) == 0 && !m.resident.shuttingDown
		m.mu.Unlock()
		if !allowed {
			err = computer.ErrChanged
		} else {
			switch phase {
			case "observe":
				result, err = driver.Capture(ctx)
			case "act":
				result, err = driver.Apply(ctx, frame, action)
			case "plan":
				var reply provider.CallResult
				reply, err = provider.Vision(ctx, cfg, agent.ComputerPrompt, fmt.Sprintf("Image: %d x %d px\nGoal: %s", frame.Width, frame.Height, goal), frame.JPEG)
				if err == nil {
					proposed, err = computer.Parse(reply.Text, frame)
					if scrub(reply.Text) != reply.Text || scrub(proposed.Text) != proposed.Text || scrub(proposed.Reason) != proposed.Reason {
						err = computer.ErrAction
					}
				}
			}
		}
		var picture ui.ImageSource
		if err == nil && phase != "plan" {
			picture, err = ui.DecodeBitmap(result.JPEG)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if rev != s.generation || !s.open {
			return
		}
		s.phase, s.cancel = "", nil
		if err != nil || ctx.Err() != nil {
			switch {
			case phase == "act" || errors.Is(err, computer.ErrChanged):
				s.problem = "请检查目标窗口后重新截取"
				if phase == "act" {
					s.problem = "已停止请求，外部工具可能已执行"
				}
				s.picture, s.frame = nil, computer.Frame{}
			case phase == "plan":
				s.problem = "请检查视觉模型或操作建议"
			default:
				s.problem = "请检查 Python、Pillow 和系统权限"
			}
		} else if phase == "plan" {
			s.action = proposed
		} else {
			s.frame, s.picture = result, picture
			if phase == "act" {
				s.steps++
			}
		}
		m.poke()
	}()
}

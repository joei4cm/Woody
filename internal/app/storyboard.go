package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/link"
	"woody/internal/workflow"
)

// Send just the user's brief and capability hints. Turns, local paths,
// credentials and the user's other boards never enter the planning prompt.
func planStory(ctx context.Context, s speaker, text string, models []string) (workflow.Canvas, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	prompt := agent.WorkflowPrompt(time.Now().Format("2006-01-02"))
	if slices.Contains(models, workflow.SeedanceFrame) {
		prompt += "\n本机可指定尾帧。仅在用户明确指定结束画面时，可为有首帧的 clip 添加 end 字段，编号指向另一个 shot。"
	}
	answer, err := readReply(ctx, s.cli, s.bin, s.cfg, prompt, text, func(string) {})
	if ctx.Err() != nil || err != nil || len(answer.Text) > 64000 || scrub(answer.Text) != answer.Text {
		return workflow.Canvas{}, workflow.ErrPlan
	}
	g, err := workflow.Storyboard(answer.Text, models)
	for _, n := range g.Nodes {
		if scrub(n.Text) != n.Text || !n.Sampling.Continuity.Safe(scrub) {
			return workflow.Canvas{}, workflow.ErrPlan
		}
	}
	return g, err
}

func (m *Model) requestStoryboard(d *link.Device, s *deviceStudio, o link.Operation) error {
	text := strings.TrimSpace(o.Text)
	if !d.CanReceiveDraft() || s == nil || s.cancel != nil || !o.Confirmed || text == "" || len(text) > 18000 || scrub(text) != text || o.Target != m.selectedID || o.Node == "" || len(o.Node) > 64 || scrub(o.Node) != o.Node {
		return changed
	}
	sp, ok := m.readSpeaker(o.Target)
	if !ok || sp.cli == "fake" {
		return changed
	}
	models := m.canvasModels(s.models)
	ctx, cancel := context.WithCancel(context.Background())
	s.storyID = o.Node
	s.active, s.cancel, s.problem, s.story = "storyboard", cancel, "", nil
	go func() {
		defer cancel()
		g, err := planStory(ctx, sp, text, models)
		m.mu.Lock()
		if m.sharing.studios[d] == s && d.CanReceiveDraft() {
			s.cancel, s.active, s.storyID = nil, "", ""
			switch {
			case ctx.Err() != nil:
				s.problem = "已停止"
			case err != nil:
				s.problem = "请检查工作流"
			default:
				s.story = &link.CanvasSlot{Version: o.Node, Graph: g}
				s.storyUntil = time.Now().Add(10 * time.Minute)
			}
		}
		m.mu.Unlock()
		m.poke()
	}()
	return nil
}

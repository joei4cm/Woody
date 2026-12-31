package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/runner"
)

type permissionPrompt struct {
	pickDevice bool
	event      link.Alert
	notified   map[string]bool
	notifyCtx  context.Context
	runner.Permission
	id       string
	answer   chan bool
	until    time.Time
	resolved bool
	ctx      context.Context
}

func (m *Model) askPermission(ctx context.Context, request runner.Permission) bool {
	until := time.Now().Add(2 * time.Minute)
	if end, ok := ctx.Deadline(); ok && end.Before(until) {
		until = end
	}
	p := &permissionPrompt{id: rand.Text(), Permission: request, answer: make(chan bool, 1), until: until, ctx: ctx}
	notifyCtx, done := context.WithCancel(ctx)
	defer done()
	p.notifyCtx = notifyCtx
	m.mu.Lock()
	m.permissions = append(m.permissions, p)
	a := link.Alert{State: "approval", Request: p.id, Task: p.Task}
	if d := m.gitWriter; d != nil && m.issuePermission(d) == p {
		a.Issue = d.ticket.Number
		a.Task = d.track.Task
	}
	m.publishAlert(a, p)
	m.mu.Unlock()
	m.poke()
	defer func() {
		m.mu.Lock()
		if !p.resolved {
			m.recordDecision(p, "expired")
		}
		for _, notes := range []map[*link.Device]positionNote{m.sharing.sentPositions, m.sharing.receivedPositions} {
			for dev, n := range notes {
				if n.point.Kind == "tool" && n.point.Target == p.id {
					delete(notes, dev)
				}
			}
		}
		if i := slices.Index(m.permissions, p); i >= 0 {
			m.permissions = slices.Delete(m.permissions, i, i+1)
			m.sendPendingApprovals()
		}
		m.mu.Unlock()
		m.poke()
	}()
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case result := <-p.answer:
		return result && ctx.Err() == nil && time.Now().Before(until)
	case <-ctx.Done():
	case <-timer.C:
	}
	return false
}

func (m *Model) permissionDialog(c *ui.Context, p paint) {
	if len(m.permissions) == 0 {
		return
	}
	req := m.permissions[0]
	open := true
	if !req.active() {
		return
	}
	resolve := func(ok bool) { m.decidePermission(req, ok) }
	ui.DialogBase(c.Key(req.id), &open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		width, height := c.Size()
		styleToolPanel(back, panel, p, min(560, max(260, width-32)))
		panel.Padding(18).Gap(12).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				assets.ApprovalMark(c)
				ui.Text(c, locale.T(c, "工具审批")+" · "+req.Kind).SingleLine().Bold().FontSize(16).Grow(1).Basis(0)
				assets.ApprovalClock(c, req.until)
			})
			ui.Scroll(c).Key(req.id).MaxHeight(min(368, max(56, height-168))).Children(func() {
				ui.Column(c).Gap(9).Children(func() {
					m.permissionPositions(c, p, req)
					if req.Kind == "diff" {
						ui.Text(c, locale.T(c, "在临时 Git 副本中执行，核对原项目后写回。")).FontSize(13).TextColor(p.ink2)
					} else {
						ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
							assets.Inline(c, iconRepo).TextColor(p.ink2)
							ui.Text(c, req.Repo).FontWeight(550).FontSize(13).Basis(0).Grow(1).Selectable()
						})
						ui.Text(c, req.Task).TextColor(p.ink2).FontSize(13).Selectable()
					}
					ui.Text(c, req.Title).FontSize(14).FontWeight(600).Selectable()
					ui.Column(c).Background(p.subtle).Radius(8).Padding(10).Children(func() {
						p.fonts.ToolInput(c, req.id, req.Kind, req.Input, false)
					})
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				m.actionButton(c, p, locale.T(c, "拒绝"), nil, false, false, func() { resolve(false) })
				m.actionButton(c, p, locale.T(c, "仅允许一次"), nil, true, false, func() { resolve(true) })
			})
		})
	})
	if !open {
		resolve(false)
	}
}

// Desktop, GitHub and companion decisions share the same single-use gate.
// Callers hold m.mu. A drained buffered channel must never look unanswered.
func (p *permissionPrompt) active() bool {
	return !p.resolved && p.ctx.Err() == nil && time.Now().Before(p.until)
}
func (p *permissionPrompt) decide(allow bool) bool {
	if !p.active() {
		return false
	}
	p.resolved = true
	p.answer <- allow
	return true
}

// Under the same model lock as the one-shot decision. Only a shared
// session may expose its outcome to the other paired controllers.
func (m *Model) decidePermission(p *permissionPrompt, allow bool) bool {
	if !p.decide(allow) {
		return false
	}
	decision := "denyOnce"
	if allow {
		decision = "allowOnce"
	}
	m.recordDecision(p, decision)
	return true
}

func (m *Model) recordDecision(p *permissionPrompt, decision string) {
	r := &m.resident
	for i := range r.alerts {
		a := &r.alerts[i]
		if a.State == "approval" && a.ID == p.event.ID && a.Request == p.id && a.Decision == "" {
			a.Decision = decision
			// Do not emit a second push or store the tool input.
			m.saveAlerts()
			return
		}
	}
}

// Session workers use the task ID. Isolated team jobs prefix the run ID
// with their two-byte worker/attempt index. GitHub jobs have a separate
// device-scoped approval path and never use the shared session's run ID.
func (m *Model) activeTool() *permissionPrompt {
	if len(m.permissions) == 0 || m.repoPath == "" || m.opening {
		return nil
	}
	live := m.session.Live()
	if live.State != core.StateRunning || live.Cancelling || live.Task == nil || live.Phase == "" {
		return nil
	}
	for _, p := range m.permissions {
		if !p.active() {
			continue
		}
		if p.Task == live.Task.ID && p.Repo == m.repoPath {
			return p
		}
		if m.batch != nil && len(p.Task) == len(live.Phase)+4 && strings.HasSuffix(p.Task, live.Phase) {
			return p
		}
	}
	return nil
}

func (m *Model) toolPreview(p *permissionPrompt) *link.ToolRequest {
	clean := func(text string) string {
		if p.Repo != "" {
			text = strings.ReplaceAll(text, p.Repo, "<worktree>")
		}
		if m.repoPath != "" {
			text = strings.ReplaceAll(text, m.repoPath, "<project>")
		}
		return scrub(text)
	}
	return &link.ToolRequest{ID: p.id, Kind: clean(p.Kind), Title: clean(p.Title), Input: clean(p.Input)}
}

func (p *permissionPrompt) canPreview() bool {
	return len(p.Input) <= 32<<10 && len(p.Kind) <= 128 && len(p.Title) <= 1024
}

// Preserve the initiating grant on interactive dispatches and Issue runs.
// Independently authorized pool work has no phone owner.
func (m *Model) deviceTool(d *link.Device) (*permissionPrompt, string) {
	if p := m.activeTool(); p != nil {
		return p, ""
	}
	if g := m.gitWriter; g != nil && (g.remote == nil || g.remote.device == d) {
		if p := m.issuePermission(g); p != nil {
			return p, fmt.Sprintf("Issue #%d · %s", g.ticket.Number, limited(scrub(g.ticket.Title), 160))
		}
	}
	for _, p := range m.permissions {
		if !p.active() {
			continue
		}
		if run := m.sharing.peers[p.Task]; run != nil && run.device == d && run.result.State == "running" {
			return p, limited(scrub(run.job.Goal), 240)
		}
		if pool := m.sharing.pool; pool != nil && pool.active[p.Task] != nil {
			if job := pool.inbox[p.Task]; job != nil && job.Result.State == "running" && time.Now().Before(pool.Links[job.From].Until) {
				return p, limited(scrub(job.Job.Goal), 240)
			}
		}
	}
	return nil, ""
}

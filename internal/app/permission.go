package app

import (
	"context"
	"crypto/rand"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/runner"
)

type permissionPrompt struct {
	runner.Permission
	id     string
	answer chan bool
}

func (m *Model) askPermission(ctx context.Context, request runner.Permission) bool {
	p := &permissionPrompt{id: rand.Text(), Permission: request, answer: make(chan bool, 1)}
	m.mu.Lock()
	m.permissions = append(m.permissions, p)
	m.mu.Unlock()
	m.poke()
	defer func() {
		m.mu.Lock()
		if i := slices.Index(m.permissions, p); i >= 0 {
			m.permissions = slices.Delete(m.permissions, i, i+1)
		}
		m.mu.Unlock()
		m.poke()
	}()
	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()
	select {
	case result := <-p.answer:
		return result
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
	resolve := func(ok bool) {
		select {
		case req.answer <- ok:
		default:
		}
	}
	ui.DialogBase(c.Key(req.Task), &open, func(back, panel ui.Element) {
		styleToolPanel(back, panel, p, 540)
		panel.Padding(18).Gap(12).Children(func() {
			ui.Text(c, locale.T(c, "工具审批")+" · "+req.Kind).Bold().FontSize(16)
			ui.Text(c, req.Repo+" · "+req.Task).TextColor(p.ink2).FontSize(12).Selectable()
			ui.Scroll(c).MaxHeight(230).Children(func() { ui.Text(c, req.Title+"\n"+req.Input).FontSize(13).Selectable() })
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

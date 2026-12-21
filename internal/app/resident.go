package app

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/fleet"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/push"
)

type pushSender interface {
	Status() link.PushStatus
	Send(context.Context, link.Delivery, link.Alert, string) error
}
type resident struct {
	sender                           pushSender
	sending                          chan struct{}
	shuttingDown                     bool
	background, login, notifications bool
	setLogin                         func(bool) error
	notify                           func(link.Alert) error
	prefs                            *fleet.Store
	alerts                           []link.Alert
	ledger                           *fleet.Store
	problem                          string
}
type preferences struct{ Background, Notifications bool }

// ConfigureResident is called once at startup, before opening a project.
// Login registration is always read from the OS, never inferred from a file.
func (m *Model) ConfigureResident(login bool, set func(bool) error, notify func(link.Alert) error) {
	r := &m.resident
	r.login, r.setLogin, r.notify = login, set, notify
	root := filepath.Dir(m.appearancePath)
	var err error
	r.sender, err = push.Open(filepath.Join(root, "push"))
	r.sending = make(chan struct{}, 32)
	if err != nil {
		r.problem = "请检查推送凭据"
	}
	store, err := fleet.Open(filepath.Join(root, "resident"))
	if err == nil {
		r.prefs = store
		var pref preferences
		if err = store.Load("config", &pref); err == nil {
			r.background, r.notifications = pref.Background, pref.Notifications
		}
	}
	if err != nil && !os.IsNotExist(err) {
		r.problem = "无法保存设置"
	}
}
func (m *Model) Background() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resident.background
}
func (r *resident) update(bg, notify bool) {
	if r.prefs == nil || r.prefs.Save("config", preferences{bg, notify}) != nil {
		r.problem = "无法保存设置"
		return
	}
	r.background, r.notifications, r.problem = bg, notify, ""
}
func (m *Model) loadAlerts() {
	r := &m.resident
	r.alerts, r.ledger = nil, nil
	if m.repoPath == "" || m.appearancePath == "" || strings.HasPrefix(m.poolDir(), m.repoPath+string(filepath.Separator)) {
		return
	}
	// Separate from the artifact store so opening history never triggers
	// artifact collection or touches a live task journal.
	store, err := fleet.Open(fleet.Path(filepath.Join(filepath.Dir(m.appearancePath), "alerts"), m.repoPath))
	if err == nil {
		r.ledger = store
		err = store.Load("config", &r.alerts)
		if err == nil {
			// Approval channels cannot survive process restart.
			for i := range r.alerts {
				a := &r.alerts[i]
				if a.State == "approval" && a.Decision == "" && !slices.ContainsFunc(m.permissions, func(p *permissionPrompt) bool { return p.id == a.Request && p.active() }) {
					a.Decision = "expired"
				}
			}
		}
	}
	if err != nil && !os.IsNotExist(err) {
		r.problem = "无法保存设置"
	}
}
func (m *Model) alert(state string, issue int) {
	if issue == 0 && (state == "reviewing" || state == "review-pending" || state == "review-findings") {
		m.reviewTrigger()
	}
	a := link.Alert{State: state, Issue: issue}
	if t := m.session.Task(); issue == 0 && t != nil {
		a.Task = t.ID
	}
	m.publishAlert(a, nil)
}

func (m *Model) publishAlert(a link.Alert, approval *permissionPrompt) {
	// Shutting down cancels the local wait for a durable task. Only the
	// instance that reconciles that task can report its final outcome.
	if m.resident.shuttingDown {
		return
	}
	r := &m.resident
	if approval != nil {
		a.Shared = m.activeTool() == approval
	}
	a.ID, a.When = rand.Text(), time.Now()
	r.alerts = append([]link.Alert{a}, r.alerts[:min(19, len(r.alerts))]...)
	m.saveAlerts()
	if approval != nil {
		approval.event = a
		m.sendPendingApprovals()
	} else if host := m.sharing.host; host != nil && r.sender != nil && a.State != "cancelled" {
		for _, out := range host.Deliveries() {
			m.enqueuePush(out, a, nil)
		}
	}
	if send := r.notify; r.notifications && send != nil {
		go func() {
			if send(a) != nil {
				m.mu.Lock()
				r.problem = "无法发送系统通知"
				m.mu.Unlock()
				m.poke()
			}
		}()
	}
}
func (m *Model) saveAlerts() {
	r := &m.resident
	if r.ledger != nil && r.ledger.Save("config", r.alerts) != nil {
		r.problem = "无法保存设置"
	}
}

func (m *Model) alerts() []link.Alert { return slices.Clone(m.resident.alerts) }

// StartHost restores an existing share without creating an invitation or
// accepting a project path from an external caller.
func (m *Model) StartHost(ctx context.Context) error {
	path := m.SharedProject()
	if path == "" {
		return errors.New("no active project grant")
	}
	m.Startup(path, true)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			m.mu.Lock()
			ready := !m.opening && !m.scanning
			running := m.sharing.pool != nil && m.repoPath == path
			m.mu.Unlock()
			if ready {
				if !running {
					return errors.New("could not restore the authorized project or bind its port")
				}
				return nil
			}
		}
	}
}

func (m *Model) ShowAlerts() {
	m.mu.Lock()
	m.sharing.open = len(m.permissions) == 0
	m.sharing.settings = false
	m.sharing.history = true
	m.mu.Unlock()
	m.poke()
}
func (m *Model) Startup(path string, scan bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if scan {
		m.ScanAgents()
	}
	if path != "" {
		m.OpenRepo(path)
	}
	if scan && !m.fixture && m.demo == demoNone {
		m.loadDirector()
	}
}

func (m *Model) pushAlert(h *link.Host, out link.Delivery, a link.Alert, p *permissionPrompt) {
	r := &m.resident
	defer func() { <-r.sending }()
	ctx := out.Context
	if p != nil {
		if p.notifyCtx.Err() != nil {
			return
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, p.until)
		defer cancel()
		stop := context.AfterFunc(p.notifyCtx, cancel)
		defer stop()
	}
	err := r.sender.Send(ctx, out, a, locale.Text(out.Language, a.Label()))
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || h != m.sharing.host || p != nil && !p.active() {
		return
	}
	h.PushResult(out, err != nil, errors.Is(err, push.ErrUnregistered))
}

// The workspace shows one live permission at a time. As each one is
// resolved, notify the next eligible request once per route.
func (m *Model) sendPendingApprovals() {
	host := m.sharing.host
	if host == nil || m.resident.sender == nil || len(m.permissions) == 0 {
		return
	}
	for _, out := range host.Deliveries() {
		p, _ := m.deviceTool(out.Owner())
		if p == nil || p.event.ID == "" || !p.canPreview() || p.notified[out.Route] {
			continue
		}
		if p.notified == nil {
			p.notified = map[string]bool{}
		}
		p.notified[out.Route] = true
		m.enqueuePush(out, p.event, p)
	}
}
func (m *Model) enqueuePush(out link.Delivery, a link.Alert, p *permissionPrompt) {
	// Bound outstanding sends even when a provider is unavailable.
	select {
	case m.resident.sending <- struct{}{}:
		go m.pushAlert(m.sharing.host, out, a, p)
	default:
		m.resident.problem = "无法发送系统通知"
	}
}

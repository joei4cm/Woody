package companion

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

type hint struct {
	ID    string `json:"woody_alert"`
	Route string `json:"woody_route"`
}
type mobilePush struct {
	platform, token, lang  string
	register               func(context.Context) (string, error)
	registering, restoring bool
	pending                *hint
}

func (m *Model) ConfigurePush(platform string, register func(context.Context) (string, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mobile.platform, m.mobile.register = platform, register
}
func (m *Model) PushToken(token string) {
	m.mu.Lock()
	m.mobile.token = token
	for _, h := range m.hosts {
		m.refreshPush(h)
	}
	m.mu.Unlock()
	m.refresh()
}

// A remote status alone cannot opt this device in. Local consent is stored
// with its grant in the OS vault, independently for each project host.
func (m *Model) refreshPush(h *host) {
	p := &m.mobile
	if !h.pushEnabled || h.disabling || h.pushBusy || h.pushError != "" || p.registering || p.register == nil || !fullAccess(h) || !link.Trusted(h.client.Expires) || !h.view.Work.Push.Supports(p.platform) {
		return
	}
	if p.token == "" {
		m.registerPush()
		return
	}
	if h.sentToken != p.token || h.sentLang != p.lang {
		m.writePush(h, true)
	}
}

func (m *Model) registerPush() {
	p := &m.mobile
	if p.registering || p.register == nil {
		return
	}
	p.registering = true
	register := p.register
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		token, err := register(ctx)
		m.mu.Lock()
		p.registering = false
		if err == nil && token != "" {
			p.token = token
		}
		for _, h := range m.hosts {
			if !h.pushEnabled {
				continue
			}
			if err != nil || token == "" {
				h.pushError = "请检查系统通知权限后重试"
				if h.view.Work == nil || h.view.Work.Push.Platform == "" {
					h.pushEnabled = false
				}
			} else {
				m.refreshPush(h)
			}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}
func (m *Model) writePush(h *host, on bool) {
	if h.pushBusy || !link.Trusted(h.client.Expires) || !fullAccess(h) {
		return
	}
	sub := link.Subscription{}
	if on {
		sub = link.Subscription{Platform: m.mobile.platform, Token: m.mobile.token, Language: m.mobile.lang}
		if !sub.Valid() {
			h.pushError = "请检查系统通知权限后重试"
			return
		}
	}
	// Keep a restart during an unsubscribe from re-registering this grant.
	if !on && h.pushEnabled {
		h.pushEnabled = false
		m.saveTrusted()
	}
	h.disabling = !on
	h.pushBusy = true
	c := h.client
	go func() {
		err := c.SetPush(context.Background(), sub)
		m.mu.Lock()
		defer func() { m.mu.Unlock(); m.refresh() }()
		h.pushBusy = false
		if !slices.Contains(m.hosts, h) || h.expired {
			return
		}
		if err != nil {
			h.pushError = "请求结果未知，请核对最新状态后再操作"
		} else {
			h.pushError = ""
			h.disabling = false
			h.pushEnabled = on
			h.sentToken, h.sentLang = sub.Token, sub.Language
			if h.view.Work != nil {
				h.view.Work.Push.Platform = sub.Platform
				h.view.Work.Push.Failed = false
			}
			m.saveTrusted()
			m.refreshPush(h)
		}
		h.next = time.Time{}
	}()
}

var opaque = regexp.MustCompile("^[a-zA-Z0-9]{26}$")

func parseHint(data []byte) *hint {
	var v hint
	if len(data) > 8192 || json.Unmarshal(data, &v) != nil || !opaque.MatchString(v.ID) || !opaque.MatchString(v.Route) {
		return nil
	}
	return &v
}
func (m *Model) pushHost(v *hint) *host {
	for _, h := range m.hosts {
		if h.pushEnabled && !h.expired && link.Trusted(h.client.Expires) && h.client.PushRoute() == v.Route {
			return h
		}
	}
	return nil
}

// Pushes cannot supply an endpoint, a task number, a command or approval.
// A tap must resolve against a snapshot fetched AFTER the tap.
func (m *Model) OpenPush(data []byte) {
	v := parseHint(data)
	if v == nil {
		return
	}
	m.mu.Lock()
	m.mobile.pending = v
	m.resolveTap()
	m.mu.Unlock()
	m.refresh()
}
func (m *Model) resolveTap() {
	v := m.mobile.pending
	if v == nil || m.mobile.restoring {
		return
	}
	m.mobile.pending = nil
	if h := m.pushHost(v); h != nil {
		m.selectHost(h)
		h.goTo(settings)
		h.panel = "alerts"
		h.tap = v
	}
}
func (m *Model) PushMessage(data []byte) {
	v := parseHint(data)
	if v == nil {
		return
	}
	m.mu.Lock()
	if h := m.pushHost(v); h != nil {
		h.next = time.Time{}
	}
	m.mu.Unlock()
	m.refresh()
}

func (m *Model) followAlert(h *host, id string) {
	if !fullAccess(h) {
		return
	}
	w := h.view.Work
	for _, a := range w.Alerts {
		if a.ID != id {
			continue
		}
		if w.Alerts[0].ID == id {
			m.acknowledgeAlert(h)
		}
		if a.State == "approval" && a.Decision != "" {
			h.goTo(settings)
			h.panel = "alerts"
			return
		}
		if a.State == "approval" {
			if w.Permission != nil && a.Request != "" && a.Request == w.Permission.ID && time.Now().Before(h.permissionUntil) {
				h.openApproval(false)
				return
			}
			break
		}
		if a.Peer && a.Receipt != nil {
			h.goTo(settings)
			h.panel = "receipt"
			h.focusedTask = a.ID
			return
		}
		if a.Task != "" && a.Task == w.CurrentTask && w.Permission == nil && (a.State != "planned" || h.view.CanConfirm) {
			h.goTo(task)
			return
		}
		for _, record := range w.Tasks {
			if record.ID == "" || record.ID != a.Task {
				continue
			}
			h.goTo(task)
			if a.Issue > 0 && a.Issue == record.Issue && w.GitHub {
				h.enterGitHub(a.Issue)
			} else {
				h.history = "协作板"
				h.filter = ""
				h.focusedTask = record.ID
			}
			return
		}
		break
	}
	h.goTo(settings)
	h.panel = "alerts"
	h.notice = "通知已过期或任务已变更"
}

func (m *Model) pushControls(c *ui.Context, h *host) {
	p := &m.mobile
	if p.platform == "" {
		return
	}
	status := h.view.Work.Push
	enabled := status.Platform != ""
	busy := h.pushBusy || p.registering
	reason := ""
	switch {
	case !link.Trusted(h.client.Expires):
		reason = "请在主机选择「信任至撤销」后重新配对"
	case m.credentials.problem != "":
		reason = vaultError
	case p.register == nil:
		reason = "此版本未配置 Firebase"
	case !status.Supports(p.platform):
		reason = "请检查推送凭据"
	}
	card(c, func() {
		ui.Row(c).Gap(10).MinHeight(48).AlignItems(ui.Center).Children(func() {
			disabled := busy || (!enabled && reason != "")
			label := locale.T(c, "锁屏推送")
			row := assets.Control(c).Label(label).Grow(1).Basis(0).MinHeight(48).AlignItems(ui.Center).Disabled(disabled)
			row.Children(func() { ui.Text(c, label).FontSize(15).Bold().Grow(1) })
			on := enabled
			changed := ui.Switch(c, &on).Label(label).Disabled(disabled).Changed()
			if row.Clicked() {
				on = !enabled
				changed = true
			}
			if changed && !disabled {
				h.pushError = ""
				if on {
					h.pushEnabled = true
					m.registerPush()
				} else {
					m.writePush(h, false)
				}
			}
		})
		if reason == "" {
			muted(c, locale.T(c, "仅显示任务状态。点击后连接主机，审批需再次确认。"))
		} else {
			muted(c, locale.T(c, reason))
		}
		problem := h.pushError
		if status.Failed && problem == "" {
			problem = "无法发送系统通知"
		}
		if busy {
			muted(c, locale.T(c, "正在连接…"))
		} else if problem != "" {
			ui.Text(c, locale.T(c, problem)).FontSize(13).TextColor(c.Theme().Danger)
			if (reason == "" || h.disabling) && m.button(c, locale.T(c, "请重试"), false, false) {
				h.pushError = ""
				h.sentToken = ""
				if !h.disabling && p.register != nil && reason == "" {
					h.pushEnabled = true
					m.registerPush()
				} else {
					m.writePush(h, false)
				}
			}
		}
	})
}

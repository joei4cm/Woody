// Package companion drives a native multi-host dashboard. Each card owns
// its own credential, pending confirmation, draft and snapshot.
package companion

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"woody/internal/link"
)

type host struct {
	rechecking                     bool
	recovery                       phoneRecovery
	disabling                      bool
	pushEnabled, pushBusy          bool
	pushError, sentToken, sentLang string
	tap                            *hint
	focusedTask                    string
	desk
	client                        link.Client
	view                          link.Snapshot
	draft, problem, armed, notice string
	newAlert                      bool
	busy, expired                 bool
	next                          time.Time
}
type Model struct {
	suspended   bool
	activation  uint64
	mobile      mobilePush
	credentials credentials
	readAlerts  []string
	onlyPending bool
	style
	mu                            sync.Mutex
	hosts                         []*host
	selected                      *host
	pairing, waiting              bool
	endpoint, code, name, problem string
	inviteAddress                 string
	Refresh                       func()
}

func New() *Model { return &Model{pairing: true, name: runtime.GOOS} }
func (m *Model) refresh() {
	if m.Refresh != nil {
		m.Refresh()
	}
}
func (m *Model) pair() {
	base, e := link.Endpoint(m.endpoint)
	if m.inviteAddress != "" && base != m.inviteAddress {
		m.inviteAddress, m.code, m.problem = "", "", "配对信息无效或主机地址不匹配"
		return
	}
	if e != nil {
		m.problem = e.Error()
		return
	}
	for _, h := range m.hosts {
		if h.client.Endpoint == base {
			m.problem = "已添加此主机，请先断开旧连接"
			return
		}
	}
	m.waiting = true
	m.problem = ""
	code, name := m.code, m.name
	m.inviteAddress = ""
	go func() {
		client, err := link.Pair(context.Background(), base, code, name)
		m.mu.Lock()
		m.waiting = false
		m.code = ""
		if err != nil {
			m.problem = err.Error()
		} else {
			h := &host{client: client}
			m.hosts = append(m.hosts, h)
			m.selectHost(h)
		}
		m.mu.Unlock()
		m.refresh()
	}()
}
func (m *Model) selectHost(h *host) {
	if m.selected != nil {
		m.selected.recovery.comparing = false
		m.selected.positionMenu = false
		m.selected.checkingPosition = ""
		m.selected.tap = nil
		m.selected.leaveGitHub()
		m.selected.armed = ""
		m.selected.pending = nil
	}
	if m.pairing {
		m.inviteAddress = ""
		m.code = ""
		m.endpoint = ""
		m.problem = ""
	}
	m.selected = h
	m.pairing = false
	if h != nil {
		h.next = time.Time{}
		if link.Trusted(h.client.Expires) && !h.expired && m.credentials.preferred != h {
			m.credentials.preferred = h
			m.saveTrusted()
		}
	}
}
func (m *Model) remove(h *host) {
	m.forgetPhone(h)
	if m.credentials.preferred == h {
		m.credentials.preferred = nil
	}
	m.hosts = slices.DeleteFunc(m.hosts, func(item *host) bool { return item == h })
	m.selectHost(nil)
	m.pairing = len(m.hosts) == 0
	if link.Trusted(h.client.Expires) {
		m.saveTrusted()
	}
	go func() { _ = h.client.Disconnect(context.Background()) }()
}

// One request in flight per host. Commands are never retried. If the
// response was lost, a read refreshes state before another action.
func (m *Model) poll(h *host, action string) {
	m.request(h, action, nil)
}
func (m *Model) request(h *host, action string, op *link.Operation) {
	if h.busy || h.expired || m.suspended || h.rechecking && (action != "" || op != nil) {
		return
	}
	if op != nil && op.Kind == "takeDraft" {
		if !op.Confirmed || !h.canTakeDraft(op.Target) || op.Revision != h.view.Work.Revision {
			return
		}
		h.claim = &draftClaim{offer: *h.view.Work.Offer, local: h.formFor().text}
		if !h.writePhone() {
			h.claim = nil
			h.pending = nil
			h.notice = "无法保存接续进度"
			return
		}
	}
	h.busy = true
	activation := m.activation
	positionID := h.checkingPosition
	tap := h.tap
	cmd := link.Command{Version: h.view.Version, Action: action, Op: op}
	write := action != "" || op != nil
	active := h.formFor()
	if op != nil {
		if op.Revision == "" {
			op.Revision = h.view.Work.Revision
		}
		cmd.Version = ""
	}
	if action == link.Plan {
		cmd.Goal = strings.TrimSpace(h.draft)
	}
	if write {
		h.armed = ""
		h.notice = ""
	}
	go func() {
		ctx := context.Background()
		var sent error
		if write {
			sent = h.client.Send(ctx, cmd)
		}
		snap, err := h.client.Fetch(ctx)
		m.mu.Lock()
		h.busy = false
		h.next = time.Now().Add(4 * time.Second)
		if m.selected == h && snap.Work != nil && (snap.Work.Waiting || snap.Work.Asking || snap.Work.Calling || snap.CanCancel) {
			h.next = time.Now().Add(time.Second)
		}
		// A response to a pre-lock request can settle a receipt, but may
		// never unlock the old workspace after a suspend/resume boundary.
		if activation != m.activation {
			h.next = time.Time{}
		} else if err == nil {
			h.rechecking = false
		}
		if err != nil {
			h.problem = err.Error()
			h.pending = nil
			h.armed = ""
			if errors.Is(err, link.ErrAccess) {
				h.expired = true
				if m.credentials.preferred == h {
					m.credentials.preferred = nil
				}
				m.forgetPhone(h)
				if link.Trusted(h.client.Expires) {
					m.saveTrusted()
				}
				h.desk = desk{}
				h.view = link.Snapshot{}
			}
		} else {
			if h.view.Version != snap.Version {
				h.armed = ""
				h.notice = ""
			}
			h.problem = ""
			if snap.Work != nil {
				h.newAlert = len(snap.Work.Alerts) > 0 && !slices.Contains(m.readAlerts, snap.Work.Alerts[0].ID)
				m.cleanupTrips(h.workTrips, snap.Work.Routes)
			}
			if (snap.Work == nil || !snap.Control) && h.recovery.store != nil {
				m.forgetPhone(h)
				h.desk = desk{}
			}
			h.syncDesk(snap)
			h.view = snap
			if snap.Work != nil && slices.Contains(m.hosts, h) {
				m.recoverPhone(h)
				m.refreshPush(h)
				if h.tap != nil && m.selected == h {
					if tap != h.tap {
						h.next = time.Time{}
					} else {
						h.tap = nil
						m.followAlert(h, tap.ID)
					}
				}
			}
		}
		if positionID != "" && h.checkingPosition == positionID {
			h.checkingPosition = ""
			if m.selected == h && err == nil && h.tap == nil && tap == nil && !h.resumePosition(positionID) {
				h.notice = "主机状态已更新，请重新核对"
			}
		}
		hadClaim := h.claim != nil
		taking := op != nil && op.Kind == "takeDraft"
		if h.claim != nil && !h.expired && slices.Contains(m.hosts, h) {
			// A 204 is definitive. After a lost response, reconcile only from
			// a fresh receipt on this device, never by replaying the command.
			ack := taking && sent == nil || err == nil && snap.Work != nil && snap.Work.TakenDraft == h.claim.offer.ID
			if ack {
				if taking {
					sent = nil
				}
				m.receiveDraft(h)
			} else if err == nil || taking && !errors.Is(sent, link.ErrNetwork) {
				h.claim = nil
			}
		}
		if sent != nil {
			h.notice = sent.Error()
			if errors.Is(sent, link.ErrNetwork) {
				h.notice = "请求结果未知，请核对最新状态后再操作"
			}
		} else if write && !taking {
			if action == link.Plan && strings.TrimSpace(h.draft) == cmd.Goal {
				h.draft = ""
			}
			if op != nil {
				h.completed(*op, active)
			} else {
				h.notice = "主机已接收操作"
			}
		}
		if (write || hadClaim) && !h.expired && slices.Contains(m.hosts, h) {
			h.writePhone()
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

// Only an explicit paste reads the clipboard. Never send an older code to
// an address from a different invitation or initiate pairing on paste.
func (m *Model) pasteInvitation(text string) {
	if m.waiting || !m.pairing {
		return
	}
	base, code, ok := link.ParseInvitation(text)
	if !ok || strings.TrimSpace(m.endpoint) != "" && strings.TrimSuffix(strings.TrimSpace(m.endpoint), "/") != base {
		m.problem = "配对信息无效或主机地址不匹配"
		return
	}
	m.endpoint, m.code, m.problem, m.inviteAddress = base, code, "", base
}

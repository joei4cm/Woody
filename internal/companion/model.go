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

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/nearby"
	"woody/internal/workflow"
)

type host struct {
	arenaPanel                     assets.ArenaPanel
	arenaScope                     string
	lesson                         assets.LearningPanel
	lessonReview                   bool
	loanPicker                     assets.Lending
	guidance                       assets.Guidance
	shelf                          assets.Shelf
	outstanding                    *writeRecord
	receiptFloor                   uint64
	checkingReceipt                bool
	failures                       int
	readCancel                     context.CancelFunc
	switchedFrom                   string
	switchedUntil                  time.Time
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
	updates      assets.Updates
	habits       assets.Habits
	softKeyboard bool
	networkTimer *time.Timer
	networkEpoch uint64
	join         pairingFlow
	suspended    bool
	activation   uint64
	mobile       mobilePush
	credentials  credentials
	readAlerts   []string
	onlyPending  bool
	style
	mu                            sync.Mutex
	hosts                         []*host
	selected                      *host
	pairing, waiting              bool
	endpoint, code, name, problem string
	inviteAddress                 string
	Refresh                       func()
}

func New() *Model {
	return &Model{softKeyboard: runtime.GOOS == "android" || runtime.GOOS == "ios", pairing: true, name: runtime.GOOS, join: pairingFlow{search: nearby.Search}}
}
func (m *Model) refresh() {
	if m.Refresh != nil {
		m.Refresh()
	}
}
func (m *Model) selectHost(h *host) {
	if m.selected != nil {
		m.selected.studio.stopDownload()
		m.selected.studio.pauseCanvas()
		m.selected.approvalBack = nil
		m.selected.recovery.comparing = false
		m.selected.positionMenu = false
		m.selected.checkingPosition = ""
		m.selected.tap = nil
		m.selected.leaveGitHub()
		m.selected.armed = ""
		m.selected.pending = nil
	}
	if m.pairing {
		m.cancelJoin()
		m.join.results = nil
		m.join.manual, m.join.searched = false, false
		m.join.query = ""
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
	h.cancelRead()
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
// Keep active work responsive. An idle host on the all-hosts screen
// doesn't need a full snapshot every four seconds. Network changes, taps
// and explicit selections still request an immediate refresh.
func refreshInterval(selected, h *host, s link.Snapshot) time.Duration {
	w := s.Work
	active := s.CanCancel || s.State == "running" || s.State == "planning" || w != nil && (w.Waiting || w.Asking || w.Calling)
	switch {
	case selected == h && h.panel == "studio" && !h.studio.canvas.open && w != nil && w.Studio != nil && slices.ContainsFunc(w.Studio.Plans, func(p link.Launch) bool { return p.State == workflow.Running }):
		// Reuse the foreground snapshot cadence. Never start a second
		// poller, poll after suspension, or accelerate nonselected hosts.
		return time.Second
	case selected == h && active:
		return time.Second
	case selected == h || active || s.CanConfirm || h.outstanding != nil || w != nil && w.Permission != nil:
		return 4 * time.Second
	case selected == nil:
		return 12 * time.Second
	default:
		return 20 * time.Second
	}
}

func (m *Model) poll(h *host, action string) {
	m.request(h, action, nil)
}
func (m *Model) request(h *host, action string, op *link.Operation) {
	if h.busy || h.expired || m.suspended || (h.rechecking || h.problem != "") && (action != "" || op != nil) {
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
	if kind := trackedWrite(cmd); kind != "" {
		ticket, ok := h.reserveWrite(kind)
		if !ok {
			h.pending = nil
			return
		}
		cmd.Ticket = ticket
	}
	h.busy = true
	if write {
		h.armed = ""
		h.notice = ""
	}
	// A path change may cancel an obsolete read. Never cancel or replay
	// a mutation just because the interface changed underneath it.
	ctx, cancel := context.WithCancel(context.Background())
	if !write {
		h.readCancel = cancel
	}
	epoch := m.networkEpoch
	go func() {
		defer cancel()
		previous, paths := h.client.ActiveEndpoint(), h.client.Routes()
		var sent error
		if write {
			sent = h.client.Send(ctx, cmd)
		}
		snap, err := h.client.Fetch(ctx)
		m.mu.Lock()
		h.busy = false
		h.readCancel = nil
		if !write && ctx.Err() != nil && !errors.Is(err, link.ErrAccess) {
			h.next = time.Time{}
			m.mu.Unlock()
			m.refresh()
			return
		}
		h.next = time.Now().Add(refreshInterval(m.selected, h, snap))
		// A response to a pre-lock request can settle a receipt, but may
		// never unlock the old workspace after a suspend/resume boundary.
		if errors.Is(err, link.ErrNetwork) {
			h.failures = min(h.failures+1, 7)
			h.next = time.Now().Add(retryDelay(h.failures))
		} else if err == nil {
			if h.failures > 0 {
				h.switchedFrom = ""
				h.switchedUntil = time.Now().Add(4 * time.Second)
			}
			h.failures = 0
		}
		if activation != m.activation || epoch != m.networkEpoch {
			h.next = time.Time{}
		} else if err == nil {
			h.rechecking = false
		}
		if err != nil {
			h.problem = err.Error()
			h.pending = nil
			h.armed = ""
			h.studio.pauseCanvas()
			if errors.Is(err, link.ErrAccess) {
				h.studio.stopDownload()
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
				if h.notice != "请求结果未知，请核对最新状态后再操作" {
					h.notice = ""
				}
			}
			h.problem = ""
			if active := h.client.ActiveEndpoint(); previous != active {
				h.studio.pauseCanvas()
				h.switchedFrom, h.switchedUntil = networkName(previous), time.Now().Add(4*time.Second)
				h.armed = ""
				if h.pending != nil {
					h.pending = nil
					h.notice = "主机状态已更新，请重新核对"
				}
			}
			if paths != h.client.Routes() && link.Trusted(h.client.Expires) && slices.Contains(m.hosts, h) {
				m.saveTrusted()
			}
			if snap.Work != nil {
				h.newAlert = len(snap.Work.Alerts) > 0 && !slices.Contains(m.readAlerts, snap.Work.Alerts[0].ID)
				m.cleanupTrips(h.workTrips, snap.Work.Routes)
			}
			if (snap.Work == nil || !snap.Control) && h.recovery.store != nil {
				m.forgetPhone(h)
				h.desk = desk{}
			}
			if snap.Work == nil || snap.Work.Studio == nil || !snap.Control {
				h.studio.stopDownload()
				h.studio = mobileStudio{}
				if h.panel == "studio" {
					h.panel = ""
				}
			}
			h.syncDesk(snap)
			h.view = snap
			if h.studio.inline.ID != "" && !h.hasOutput(h.studio.inline) {
				h.studio.stopDownload()
			}
			if snap.Work != nil && slices.Contains(m.hosts, h) {
				m.recoverPhone(h)
				if snap.Work.Studio != nil {
					h.studio.authorizeBoards(snap.Work.Studio)
					h.studio.canvas.sync(snap.Work.Studio.Canvas)
					h.recheckResults()
					h.studio.album.Recheck(snap.Work.Studio.Materials)
				}
				h.observeReceipt()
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
		if cmd.Ticket != nil {
			h.finishWrite(cmd.Ticket, sent)
			if errors.Is(sent, link.ErrNetwork) && err == nil && snap.Receipt != nil && snap.Receipt.WriteTicket == *cmd.Ticket && snap.Receipt.State == link.Admitted {
				sent = nil
			}
		}
		if sent != nil {
			h.notice = sent.Error()
			if errors.Is(sent, link.ErrNetwork) {
				h.notice = ""
				if cmd.Ticket == nil {
					h.notice = "请求结果未知，请核对最新状态后再操作"
				}
			}
		} else if write && !taking {
			if action == link.Plan && strings.TrimSpace(h.draft) == cmd.Goal {
				h.draft = ""
			}
			if op != nil {
				h.completed(*op, active)
			} else if h.outstanding == nil {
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
	if m.waiting || !m.pairing || m.join.preview != nil || m.join.stopCheck != nil {
		return
	}
	base, code, ok := link.ParseInvitation(text)
	if !ok || strings.TrimSpace(m.endpoint) != "" && strings.TrimSuffix(strings.TrimSpace(m.endpoint), "/") != base {
		m.problem = "配对信息无效或主机地址不匹配"
		return
	}
	m.endpoint, m.code, m.problem, m.inviteAddress = base, code, "", base
}

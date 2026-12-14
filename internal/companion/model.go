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
	client                        link.Client
	view                          link.Snapshot
	draft, problem, armed, notice string
	busy, expired                 bool
	next                          time.Time
}
type Model struct {
	mu                            sync.Mutex
	hosts                         []*host
	selected                      *host
	pairing, waiting              bool
	endpoint, code, name, problem string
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
		m.selected.armed = ""
	}
	if m.pairing {
		m.code = ""
		m.endpoint = ""
		m.problem = ""
	}
	m.selected = h
	m.pairing = false
	if h != nil {
		h.next = time.Time{}
	}
}
func (m *Model) remove(h *host) {
	m.hosts = slices.DeleteFunc(m.hosts, func(item *host) bool { return item == h })
	m.selectHost(nil)
	m.pairing = len(m.hosts) == 0
	go func() { _ = h.client.Disconnect(context.Background()) }()
}

// One request in flight per host. Commands are never retried. If the
// response was lost, a read refreshes state before another action.
func (m *Model) poll(h *host, action string) {
	if h.busy || h.expired {
		return
	}
	h.busy = true
	cmd := link.Command{Version: h.view.Version, Action: action}
	if action == link.Plan {
		cmd.Goal = strings.TrimSpace(h.draft)
	}
	if action != "" {
		h.armed = ""
		h.notice = ""
	}
	go func() {
		ctx := context.Background()
		var sent error
		if action != "" {
			sent = h.client.Send(ctx, cmd)
		}
		snap, err := h.client.Fetch(ctx)
		m.mu.Lock()
		h.busy = false
		h.next = time.Now().Add(4 * time.Second)
		if err != nil {
			h.problem = err.Error()
			h.armed = ""
			if errors.Is(err, link.ErrAccess) {
				h.expired = true
				h.view = link.Snapshot{}
			}
		} else {
			if h.view.Version != snap.Version {
				h.armed = ""
				h.notice = ""
			}
			h.problem = ""
			h.view = snap
		}
		if sent != nil {
			h.notice = sent.Error()
			if errors.Is(sent, link.ErrNetwork) {
				h.notice = "请求结果未知，请核对最新状态后再操作"
			}
		} else if action != "" {
			if action == link.Plan && strings.TrimSpace(h.draft) == cmd.Goal {
				h.draft = ""
			}
			h.notice = "主机已接收操作"
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

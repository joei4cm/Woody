package companion

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestReceiptAcrossTabsAndRestart(t *testing.T) {
	var mu sync.Mutex
	srv, e := link.Listen(&mu, func() link.Snapshot { return link.Snapshot{Project: "test", Version: "v1"} }, func(link.Command) bool { return true }, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); srv.Close() }()
	srv.WorkView = func(link.Snapshot) *link.Workbench {
		return &link.Workbench{Node: "host", CurrentTask: "task-1", Revision: "rev1"}
	}
	srv.SaveTrusted = func([]link.TrustedDevice) error { return nil }
	srv.InviteTrusted(true)
	c, e := link.Pair(t.Context(), srv.Address, srv.Code, "mobile")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	load := func() (*Model, *host) {
		m := New()
		m.LoadAppearance(dir)
		m.credentials.vault = &memoryVault{}
		v, e := c.Fetch(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		h := &host{client: c, view: v, next: time.Now().Add(time.Hour)}
		m.hosts = []*host{h}
		m.selected = h
		m.recoverPhone(h)
		h.observeReceipt()
		if h.recovery.store == nil {
			t.Fatal("missing durable store")
		}
		return m, h
	}
	m, h := load()
	ticket, ok := h.reserveWrite(link.Confirm)
	if !ok || ticket == nil {
		t.Fatal("no ticket")
	}
	if err := c.Send(t.Context(), link.Command{Ticket: ticket, Version: "v1", Action: link.Confirm}); err != nil {
		t.Fatal(err)
	}
	h.finishWrite(ticket, link.ErrNetwork)
	h.goTo(chat)
	h.goTo(task)
	if h.outstanding == nil {
		t.Fatal("forgot across tabs")
	}
	m.Suspend()
	m, h = load()
	if h.outstanding == nil || h.outstanding.State != link.Admitted || h.outstanding.Task != "task-1" || h.outstanding.sending {
		t.Fatal("lost admission across restart")
	}
	if _, ok := h.reserveWrite(link.Confirm); ok {
		t.Fatal("unacknowledged repeat")
	}
	m.forgetPhone(h)
	if h.outstanding != nil {
		t.Fatal("receipt after revoke")
	}
}

func TestCheckReceiptBeforeRestarting(t *testing.T) {
	m, h, _ := pairedTask()
	h.view.Receipt = &link.Receipt{}
	h.outstanding = &writeRecord{Kind: link.Confirm}
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "确认计划"); ok {
		t.Fatal("reoffered unconfirmed action")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "核对回执"); !ok || b.Offscreen {
		t.Fatal("missing receipt action")
	}
	h.view.CanCancel = true
	h.view.CanConfirm = false
	h.view.State = "running"
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "停止任务"); !ok {
		t.Fatal("receipt blocked cancellation")
	}
}

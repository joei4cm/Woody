package companion

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestPhoneAndTablet(t *testing.T) {
	var lock sync.Mutex
	var ops int
	srv, err := link.Listen(&lock, func() link.Snapshot {
		return link.Snapshot{Project: "app", Goal: "test", Version: "first", CanConfirm: true, State: "planned"}
	}, func(cmd link.Command) bool { ops++; return true }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	lock.Lock()
	srv.Invite(true)
	code := srv.Code
	lock.Unlock()
	m := New()
	m.endpoint, m.code = srv.Address, code
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tt.Frame()
	}
	click("配对并连接")
	wait := func() {
		t.Helper()
		for i := 0; i < 200; i++ {
			tt.Frame()
			m.mu.Lock()
			ok := m.selected != nil && !m.selected.busy && m.selected.view.State != ""
			m.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("connection timed out")
	}
	wait()
	click("确认计划")
	lock.Lock()
	n := ops
	lock.Unlock()
	if n != 0 {
		t.Fatal("skipped execution confirmation")
	}
	click("开始执行")
	wait()
	lock.Lock()
	n = ops
	lock.Unlock()
	if n != 1 {
		t.Fatal("missing control")
	}
	click("返回")
	if !tt.HasText("app") {
		t.Fatal("missing phone list")
	}
	var otherLock sync.Mutex
	other, err := link.Listen(&otherLock, func() link.Snapshot {
		return link.Snapshot{Project: "alternate", State: "planned", CanConfirm: true}
	}, func(link.Command) bool { t.Error("reader sent control to second host"); return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { otherLock.Lock(); defer otherLock.Unlock(); other.Close() }()
	otherLock.Lock()
	other.Invite(false)
	code = other.Code
	otherLock.Unlock()

	tt = ui.NewTester(m.View, 1024, 768)
	tt.Frame()
	wait()
	click("确认计划")
	m.mu.Lock()
	first := m.selected
	first.draft = "unsent"
	armed := first.armed
	m.mu.Unlock()
	if armed != link.Confirm {
		t.Fatal("expected pending confirmation")
	}
	click("＋ 主机")
	m.mu.Lock()
	m.endpoint, m.code = other.Address, code
	m.mu.Unlock()
	tt.Frame()
	click("配对并连接")
	wait()
	tt.Frame()
	m.mu.Lock()
	switched := m.selected != first && m.selected.draft == "" && m.selected.armed == "" && first.armed == ""
	m.mu.Unlock()
	if !switched || !tt.HasText("只读") || !tt.HasText("alternate") {
		t.Fatal("failed to isolate the two hosts")
	}
	if _, ok := tt.Find("确认计划"); ok {
		t.Fatal("controls on read-only device")
	}
	click(srv.Address)
	wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.selected != first || first.draft != "unsent" || first.armed != "" {
		t.Fatal("lost draft or restored stale confirmation")
	}
}

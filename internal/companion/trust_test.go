package companion

import (
	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"woody/internal/link"
)

type memoryVault struct {
	sync.Mutex
	data []byte
}

func (v *memoryVault) Get(string) ([]byte, error) {
	v.Lock()
	defer v.Unlock()
	if v.data == nil {
		return nil, mygo.ErrSecretNotFound
	}
	return v.data, nil
}
func (v *memoryVault) Set(_ string, data []byte) error {
	v.Lock()
	defer v.Unlock()
	v.data = data
	return nil
}
func (v *memoryVault) Delete(key string) error { return v.Set(key, nil) }

func TestTrustedVault(t *testing.T) {
	var mu sync.Mutex
	server, e := link.Listen(&mu, func() link.Snapshot { return link.Snapshot{Project: "test"} }, nil, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); server.Close() }()
	server.SaveTrusted = func([]link.TrustedDevice) error { return nil }
	server.InviteTrusted(false)
	v := &memoryVault{}
	wait := func(f func() bool) {
		t.Helper()
		for range 300 {
			if f() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("vault timeout")
	}
	restore := func() *Model {
		m := New()
		m.RestoreTrusted(v)
		wait(func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.waiting })
		return m
	}
	m := restore()
	m.mu.Lock()
	m.endpoint, m.code = server.Address, server.Code
	m.pair()
	m.mu.Unlock()
	waitPreview(t, m)
	m.mu.Lock()
	m.confirmPair()
	m.mu.Unlock()
	wait(func() bool { _, e := v.Get(hostKey); return e == nil })
	next := restore()
	if next.selected == nil {
		t.Fatal("not restored")
	}
	if s, e := next.selected.client.Fetch(t.Context()); e != nil || s.Project != "test" || s.Control {
		t.Fatal("invalid credential", e)
	}
	next.mu.Lock()
	next.remove(next.selected)
	next.mu.Unlock()
	wait(func() bool { _, e := v.Get(hostKey); return e == mygo.ErrSecretNotFound })
	if restore().selected != nil {
		t.Fatal("disconnect not saved")
	}
}

func TestTrustedAlertRead(t *testing.T) {
	dir := t.TempDir()
	m, h, _ := pairedTask()
	m.LoadAppearance(dir)
	id := rand.Text()
	h.view.Work.Alerts = []link.Alert{{ID: id, State: "reviewing", When: time.Now(), Issue: 8}}
	h.newAlert = true
	h.tab = settings
	h.panel = "alerts"
	tt := ui.NewTester(m.View, 320, 740)
	tt.Frame()
	if _, ok := tt.Find("GitHub #8 · 待验收"); !ok || h.newAlert {
		t.Fatal("did not show new alert")
	}
	next := New()
	next.LoadAppearance(dir)
	if len(next.readAlerts) != 1 || next.readAlerts[0] != id {
		t.Fatal("replayed alert")
	}
}

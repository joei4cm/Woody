package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func trustedPair(t *testing.T, m *Model, full bool) link.Client {
	t.Helper()
	m.mu.Lock()
	m.startSharing()
	h := m.sharing.host
	h.InviteTrusted(full)
	code := h.Code
	m.mu.Unlock()
	c, err := link.Pair(t.Context(), h.Address, code, "trusted tablet")
	if err != nil || !link.Trusted(c.Expires) {
		t.Fatal("trust not granted", err)
	}
	t.Cleanup(m.CloseSharing)
	return c
}

func TestTrustedHostLifecycle(t *testing.T) {
	m := workspaceModel(t)
	temporary := grantWork(t, m, true)
	if time.Until(temporary.Expires) < 36*time.Hour || link.Trusted(temporary.Expires) {
		t.Fatal("temporary duration")
	}
	phone := trustedPair(t, m, true)
	pad := trustedPair(t, m, false)
	saved, e := os.ReadFile(filepath.Join(m.poolDir(), "config.json"))
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range []link.Client{phone, pad} {
		var credentials []struct{ Token string }
		if json.Unmarshal(link.EncodeCredentials([]link.Client{c}), &credentials) != nil || len(credentials) != 1 {
			t.Fatal("invalid credential")
		}
		if bytes.Contains(saved, []byte(credentials[0].Token)) {
			t.Fatal("host saved bearer")
		}
	}
	m.mu.Lock()
	m.alert("reviewing", 32)
	m.mu.Unlock()
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	if err := next.StartHost(t.Context()); err == nil {
		t.Fatal("two listeners on the same share")
	}
	next.CloseSharing()
	m.CloseSharing()
	next = NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	t.Cleanup(next.CloseSharing)
	if err := next.StartHost(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, e := temporary.Fetch(t.Context()); !errors.Is(e, link.ErrAccess) {
		t.Fatal("temporary credential restored", e)
	}
	if v, e := pad.Fetch(t.Context()); e != nil || v.Control || v.Work != nil {
		t.Fatal("reader role changed", e)
	}
	w := fetchWork(t, phone).Work
	if len(w.Alerts) != 1 || w.Alerts[0].Issue != 32 {
		t.Fatal("lost alert")
	}
	if err := phone.Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	again := reopenPool(t, next)
	if _, e := phone.Fetch(t.Context()); !errors.Is(e, link.ErrAccess) {
		t.Fatal("revoked credential restored")
	}
	if _, e := pad.Fetch(t.Context()); e != nil {
		t.Fatal(e)
	}
	again.mu.Lock()
	again.stopSharing()
	if again.SharedProject() != "" {
		t.Error("stopped host returned")
	}
	again.mu.Unlock()
}
func TestResidentPreferencesAndAlerts(t *testing.T) {
	m := workspaceModel(t)
	if err := m.StartHost(t.Context()); err == nil {
		t.Fatal("unpaired host started")
	}
	enabled := false
	sent := make(chan link.Alert, 3)
	m.ConfigureResident(false, func(v bool) error { enabled = v; return nil }, func(a link.Alert) error { sent <- a; return nil })
	if m.Background() || m.resident.notifications {
		t.Fatal("must opt in")
	}
	m.sharing.open = true
	tt := ui.NewTester(m.View, 1080, 768)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(name, err)
		}
		tt.Frame()
	}
	click("后台运行")
	click("关闭窗口后继续运行")
	click("登录时启动")
	if !m.Background() || !enabled {
		t.Fatal("toggles did not apply")
	}
	click("系统通知")
	m.alert("failed", 7)
	select {
	case a := <-sent:
		if a.Label() != "失败" || a.Issue != 7 {
			t.Fatal("incorrect alert")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no system notification")
	}
	m.resident.update(true, false)
	for range 22 {
		m.alert("ready", 0)
	}
	if len(m.resident.alerts) != 20 {
		t.Fatal("unbounded history")
	}
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	next.ConfigureResident(false, nil, nil)
	if !next.Background() || next.resident.login || next.resident.notifications {
		t.Fatal("preference mismatch")
	}
}

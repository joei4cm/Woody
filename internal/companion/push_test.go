package companion

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestPushTapRefreshAndIsolation(t *testing.T) {
	var mu sync.Mutex
	alert := link.Alert{ID: rand.Text(), State: "approval", Task: "build", Request: rand.Text(), When: time.Now()}
	permission := alert.Request
	calls := 0
	h, e := link.Listen(&mu, func() link.Snapshot { return link.Snapshot{Version: "v1", Control: true, State: "running"} }, func(link.Command) bool { calls++; return false }, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { mu.Lock(); defer mu.Unlock(); h.Close() }()
	h.Push.FCM = true
	h.SaveTrusted = func([]link.TrustedDevice) error { return nil }
	h.WorkView = func(link.Snapshot) *link.Workbench {
		return &link.Workbench{CurrentTask: "build", Alerts: []link.Alert{alert}, Permission: &link.ToolRequest{ID: permission}, PermissionMillis: 80000, Revision: "rev"}
	}
	h.WorkAction = func(*link.Device, link.Operation) error { calls++; return nil }
	h.InviteTrusted(true)
	c, e := link.Pair(t.Context(), h.Address, h.Code, "phone")
	if e != nil {
		t.Fatal(e)
	}
	vault := &memoryVault{data: link.EncodeCredentials([]link.Client{c.WithPush(true)})}
	m := New()
	m.ConfigurePush("fcm", func(context.Context) (string, error) { return strings.Repeat("x", 80), nil })
	m.mobile.lang = "en"
	wait := func(check func() bool) {
		t.Helper()
		for range 500 {
			m.mu.Lock()
			ok := check()
			m.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("push transition did not settle")
	}
	vault.Lock()
	m.RestoreTrusted(vault)
	data, _ := json.Marshal(map[string]any{"woody_alert": alert.ID, "woody_route": c.PushRoute(), "command": "allowOnce", "url": "https://bad.invalid/"})
	m.OpenPush(data)
	vault.Unlock()
	wait(func() bool { return m.selected != nil && m.selected.tap != nil })
	m.mu.Lock()
	target := m.selected
	m.poll(target, "")
	m.mu.Unlock()
	wait(func() bool { return !target.busy && target.tab == task && target.sentToken != "" })
	mu.Lock()
	deliveries := h.Deliveries()
	if len(deliveries) != 1 || calls != 0 {
		t.Error("tap sent a decision or missing registration")
	}
	permission = rand.Text()
	mu.Unlock()
	m.PushToken(strings.Repeat("y", 80))
	wait(func() bool { return !target.pushBusy && target.sentToken == strings.Repeat("y", 80) })
	m.mu.Lock()
	other := &host{}
	m.hosts = append(m.hosts, other)
	m.selectHost(other)
	m.mu.Unlock()
	m.OpenPush([]byte(`{"woody_route":"https://bad.invalid","woody_alert":"bad"}`))
	m.mu.Lock()
	if m.selected != other {
		t.Error("spoofed target accepted")
	}
	m.mu.Unlock()
	m.OpenPush(data)
	m.mu.Lock()
	if m.selected != target || target.tab == task || target.pending != nil {
		t.Error("used cached approval")
	}
	m.poll(target, "")
	m.mu.Unlock()
	wait(func() bool { return !target.busy })
	m.mu.Lock()
	if target.tab != settings || target.panel != "alerts" || target.notice == "" {
		t.Error("old push opened new approval")
	}
	m.writePush(target, false)
	m.mu.Unlock()
	wait(func() bool { return !target.pushBusy && !target.pushEnabled })
	mu.Lock()
	if len(h.Deliveries()) != 0 || calls != 0 {
		t.Error("unexpected operation")
	}
	mu.Unlock()
}
func TestPushTaskNavigation(t *testing.T) {
	m, h, _ := pairedTask()
	w := h.view.Work
	w.GitHub = true
	w.CurrentTask = "current"
	w.Tasks = []link.Task{{ID: "historical", Goal: "test"}, {ID: "gh", Issue: 7}}
	w.Alerts = []link.Alert{{ID: rand.Text(), Task: "current", State: "reviewing"}, {ID: rand.Text(), Task: "historical", State: "failed"}, {ID: rand.Text(), Task: "gh", Issue: 7, State: "reviewing"}}
	h.goTo(chat)
	m.followAlert(h, w.Alerts[0].ID)
	if h.tab != task || h.history != "" {
		t.Fatal("current task")
	}
	m.followAlert(h, w.Alerts[1].ID)
	if h.history != "协作板" || h.focusedTask != "historical" {
		t.Fatal("history")
	}
	m.followAlert(h, w.Alerts[2].ID)
	if h.history != "GitHub" || h.hub.jump != 7 {
		t.Fatal("issue")
	}
	m.followAlert(h, rand.Text())
	if h.panel != "alerts" || h.notice == "" {
		t.Fatal("unknown alert")
	}
}
func TestPushMobileControls(t *testing.T) {
	m, h, _ := pairedTask()
	h.tab = settings
	h.panel = "alerts"
	h.client.Expires = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	h.view.Work.Push.FCM = true
	m.ConfigurePush("fcm", func(context.Context) (string, error) { return "", context.Canceled })
	tt := ui.NewTester(m.View, 320, 740)
	tt.Frame()
	if e := tt.Click("锁屏推送"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	for range 200 {
		tt.Frame()
		if _, ok := tt.Find("请检查系统通知权限后重试"); ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("missing permission recovery")
}

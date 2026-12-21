package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/link"
)

func pairedHost(t *testing.T) (*Model, link.Client) {
	t.Helper()
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.thread().turns = []turn{{"PRIVATE_QUESTION", "PRIVATE_ANSWER", false, ""}}
	m.startSharing()
	t.Cleanup(m.CloseSharing)
	h := m.sharing.host
	if h == nil {
		t.Fatal(m.sharing.problem)
	}
	h.Invite(true)
	c, e := link.Pair(t.Context(), h.Address, h.Code, "tablet")
	if e != nil {
		t.Fatal(e)
	}
	return m, c
}
func readHost(t *testing.T, c link.Client) link.Snapshot {
	t.Helper()
	v, e := c.Fetch(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "PRIVATE_") {
		t.Fatal("leaked private context")
	}
	return v
}
func TestHostPlanConfirmReview(t *testing.T) {
	m, c := pairedHost(t)
	m.mu.Lock()
	m.sharing.open = true
	m.mu.Unlock()
	v := readHost(t, c)
	if !v.CanPlan {
		t.Fatalf("not ready: %+v", v)
	}
	plan := link.Command{Action: link.Plan, Version: v.Version, Goal: "implement Sub"}
	if e := c.Send(t.Context(), plan); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	v = readHost(t, c)
	if !v.CanConfirm || len(v.Steps) == 0 || v.Goal != plan.Goal {
		t.Fatalf("bad plan %+v", v)
	}
	cmd := link.Command{Action: link.Confirm, Version: v.Version}
	if e := c.Send(t.Context(), cmd); e != nil {
		t.Fatal(e)
	}
	if e := c.Send(t.Context(), cmd); !errors.Is(e, link.ErrConflict) {
		t.Fatal("accepted duplicate confirmation")
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	v = readHost(t, c)
	if !strings.Contains(v.Diff, "Sub") || len(v.Files) == 0 || v.Tests != "passed" {
		t.Fatalf("review %+v", v)
	}
	for _, op := range []string{"keep", "revert", "run", "shell", link.Confirm} {
		if e := c.Send(t.Context(), link.Command{Action: op, Version: v.Version}); !errors.Is(e, link.ErrConflict) {
			t.Fatal(op, e)
		}
	}
	if m.sessionState() != core.StateReviewing {
		t.Fatal("remote review decision")
	}
}
func TestHostStalePlanCancelAndSwitch(t *testing.T) {
	t.Setenv("WOODY_FAKE_PAUSE", "1")
	m, c := pairedHost(t)
	m.mu.Lock()
	m.draft = "PRIVATE_LOCAL"
	m.mu.Unlock()
	if readHost(t, c).CanPlan {
		t.Fatal("remote can overwrite local draft")
	}
	m.mu.Lock()
	m.draft = "first"
	m.SubmitDraft()
	m.mu.Unlock()
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	old := readHost(t, c)
	m.mu.Lock()
	m.BackToDraft()
	m.draft = "second"
	m.SubmitDraft()
	m.mu.Unlock()
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	if e := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: old.Version}); !errors.Is(e, link.ErrConflict) {
		t.Fatal("stale confirmation")
	}
	plan := readHost(t, c)
	if e := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: plan.Version}); e != nil {
		t.Fatal(e)
	}
	run := readHost(t, c)
	if !run.CanCancel {
		t.Fatal(run)
	}
	if e := c.Send(t.Context(), link.Command{Action: link.Cancel, Version: plan.Version}); !errors.Is(e, link.ErrConflict) {
		t.Fatal("stale cancellation")
	}
	if e := c.Send(t.Context(), link.Command{Action: link.Cancel, Version: run.Version}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateCancelled })
	m.mu.Lock()
	m.switchThread("another-repo", m.selectedID)
	m.mu.Unlock()
	if _, e := c.Fetch(t.Context()); e == nil {
		t.Fatal("project switch kept sharing")
	}
}
func TestDevicePanel(t *testing.T) {
	m := workspaceModel(t)
	defer m.CloseSharing()
	tt := ui.NewTester(m.View, 920, 710)
	tt.Frame()
	clickSave(t, tt, "设备连接", "开启项目共享", "生成一次性配对码", "复制配对码")
	h := m.sharing.host
	if h == nil || tt.Clipboard() == "" || tt.Clipboard() != h.Code {
		t.Fatal("missing code")
	}
	c, e := link.Pair(t.Context(), h.Address, tt.Clipboard(), "phone")
	if e != nil {
		t.Fatal(e)
	}
	if v, err := c.Fetch(t.Context()); err != nil || v.Work == nil {
		t.Fatal("default invitation must grant workbench")
	}
	tt.Frame()
	clickSave(t, tt, "撤销")
	if _, e = c.Fetch(t.Context()); !errors.Is(e, link.ErrAccess) {
		t.Fatal("revoke failed")
	}
	clickSave(t, tt, "仅允许查看任务和变更", "生成一次性配对码", "复制配对码")
	reader, err := link.Pair(t.Context(), h.Address, tt.Clipboard(), "second")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := reader.Fetch(t.Context()); err != nil || v.Work != nil || v.Control {
		t.Fatal("expected read-only")
	}
	clickSave(t, tt, "停止共享并断开所有设备")
	if m.sharing.host != nil {
		t.Fatal("server still running")
	}
}

func TestQRRequiresExplicitReveal(t *testing.T) {
	m := workspaceModel(t)
	m.startSharing()
	t.Cleanup(m.CloseSharing)
	host := m.sharing.host
	host.InviteFull()
	m.sharing.open = true
	tt := ui.NewTester(m.View, 1180, 820)
	tt.Frame()
	hint := "打开 Bullseye 扫描配对码，核对主机与权限。请勿分享截图。"
	if tt.HasText(host.Code) || tt.HasText(hint) {
		t.Fatal("visible on open")
	}
	clickSave(t, tt, "配对二维码", "主机地址")
	tt.Type("https://studio.example.ts.net")
	tt.Frame()
	tt.Frame()
	if !tt.HasText(hint) || tt.HasText(host.Code) {
		t.Fatal("missing QR or unmasked pairing text")
	}
	clickSave(t, tt, "关闭设备面板")
	if m.sharing.showQR || tt.HasText(hint) {
		t.Fatal("QR left open on dismissal")
	}
	m.sharing.open = true
	tt.Frame()
	if tt.HasText(hint) {
		t.Fatal("QR visible on reopen")
	}
}

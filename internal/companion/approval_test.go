package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
)

func approvalDesk() (*Model, *host) {
	m, h, _ := pairedTask()
	h.view.State = "running"
	h.view.CanConfirm = false
	h.view.Work.Permission = &link.ToolRequest{ID: "one", Kind: "edit", Title: "ledger.go", Input: strings.Repeat("arg\n", 800)}
	h.permissionUntil = time.Now().Add(time.Minute)
	return m, h
}

func TestApprovalPinned(t *testing.T) {
	for _, tc := range []struct {
		w, h        int
		top, bottom float32
	}{{320, 658, 28, 294}, {720, 320, 0, 24}, {1024, 768, 20, 0}} {
		m, h := approvalDesk()
		h.tab = chat
		h.openApproval(false)
		tt := ui.NewTester(m.View, tc.w, tc.h)
		tt.SetInsets(tc.top, 0, tc.bottom, 0)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.4, ReduceMotion: true})
		for _, tag := range locale.Tags() {
			tt.SetLocale(tag)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			} else {
				tt.SetDirection(ui.LeftToRight)
			}
			tt.Frame()
			for _, s := range []string{"拒绝", "仅允许一次"} {
				b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, s))
				r := b.Bounds
				if !ok || b.Offscreen || r.H < 48 || r.W < 48 || r.X < 0 || r.X+r.W > float32(tc.w)+.5 || r.Y < tc.top || r.Y+r.H > float32(tc.h)-tc.bottom+.5 {
					t.Errorf("%d %s %s out of bounds %+v", tc.w, tag, s, r)
				}
			}
		}
	}
}

func TestApprovalReturn(t *testing.T) {
	m, h := approvalDesk()
	h.tab = chat
	h.formFor().text = "unsent"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		tt.Frame()
	}
	click("工具审批 · edit")
	if h.tab != task || h.approvalBack == nil {
		t.Fatal("no route")
	}
	click("仅允许一次")
	if h.pending == nil || h.busy {
		t.Fatal("must confirm")
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if h.tab != task || h.pending != nil {
		t.Fatal("Back crossed confirmation")
	}
	click("返回 · 对话")
	if h.tab != chat || h.busy || h.formFor().text != "unsent" || h.approvalBack != nil {
		t.Fatal("lost draft or submitted a command")
	}

	h.goTo(settings)
	h.panel = "alerts"
	h.view.Work.Alerts = []link.Alert{{ID: "ping", Request: "one", State: "approval"}}
	m.followAlert(h, "ping")
	h.view.Work.Permission = nil
	tt.Frame()
	click("返回 · 任务通知")
	if h.tab != settings || h.panel != "alerts" || h.busy || h.pending != nil {
		t.Fatal("lost alert list after another device decided")
	}
}

func TestApprovalOriginIsolation(t *testing.T) {
	m, h := approvalDesk()
	h.history = "交付物"
	h.focusedTask = "record"
	h.view.Work.Tasks = []link.Task{{ID: "record"}}
	h.openApproval(false)
	m.returnFromApproval(h)
	if h.history != "交付物" || h.focusedTask != "record" {
		t.Fatal("history lost")
	}
	h.openApproval(false)
	h.view.Work.Tasks = nil
	m.returnFromApproval(h)
	if h.focusedTask != "" {
		t.Fatal("stale record")
	}
	h.view.Work.GitHub = true
	h.enterGitHub(0)
	h.openApproval(false)
	m.returnFromApproval(h)
	if h.history != "GitHub" || !h.hub.discard || h.hub.sending {
		t.Fatal("lost GitHub location or reused preview")
	}
	h.openApproval(false)
	h.view.Work.GitHub = false
	m.returnFromApproval(h)
	if h.history != "" {
		t.Fatal("returned to a disabled integration")
	}
	m.selectHost(nil)
	m.openInboxItem(m.inbox()[0])
	m.returnFromApproval(h)
	if m.selected != nil || h.approvalBack != nil || h.pending != nil {
		t.Fatal("did not return to inbox")
	}
	m.selectHost(h)
	h.goTo(chat)
	h.openApproval(false)
	m.selectHost(m.hosts[1])
	if h.approvalBack != nil {
		t.Fatal("route crossed hosts")
	}
}

func TestApprovalContext(t *testing.T) {
	m, h := approvalDesk()
	h.view.Branch = "feature/sync"
	h.view.Work.Permission.Input = "func Sync(ctx context.Context) error"
	tt := ui.NewTester(m.View, 320, 720)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "bullseye-approval")
	if !tt.HasText(h.shortHost()) || !tt.HasText(h.view.Project) {
		t.Fatal("missing approval target", tt.Texts())
	}
	if err := tt.Click("仅允许一次"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "bullseye-confirm")
	if !tt.HasText(h.client.ActiveEndpoint()) || !tt.HasText(h.view.Branch) || h.pending == nil || h.busy {
		t.Fatal("missing confirmation context", tt.Texts())
	}
}

func TestApprovalInvalidation(t *testing.T) {
	for _, kind := range []string{"allowOnce", "denyOnce"} {
		for _, change := range []string{"stable", "branch", "host grant", "agent", "goal", "content", "expiry", "connection", "offline"} {
			m, h := approvalDesk()
			h.confirm(link.Operation{Kind: kind, Target: "one"})
			next := h.view
			work := *next.Work
			req := *work.Permission
			next.Work = &work
			work.Permission = &req
			work.PermissionMillis = 45000
			switch change {
			case "branch":
				next.Branch = "other"
			case "host grant":
				next.Control = false
			case "agent":
				next.Agent = "Other"
			case "goal":
				work.PermissionGoal = "Other task"
			case "content":
				req.Input = "other input"
			case "expiry":
				work.PermissionMillis = 0
			case "connection":
				h.rechecking = true
			case "offline":
				next.Work = nil
			}
			h.syncDesk(next)
			if (h.pending != nil) != (change == "stable") || h.busy || m.selected != h {
				t.Errorf("%s %s: unexpected confirmation", kind, change)
			}
		}
	}
}

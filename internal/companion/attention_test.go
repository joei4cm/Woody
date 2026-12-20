package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestPendingTools(t *testing.T) {
	for _, width := range []int{360, 390, 1024} {
		m, a, b := pairedTask()
		m.selected = nil
		a.view.State = "running"
		a.view.CanConfirm = false
		a.view.Work.Permission = &link.ToolRequest{ID: "one", Title: "Update schedule", Kind: "edit", Input: "plan.go"}
		a.permissionUntil = time.Now().Add(time.Minute)
		tt := ui.NewTester(func(c *ui.Context) { a.next = time.Now().Add(time.Hour); m.View(c) }, width, 800)
		tt.Frame()
		click := func(s string) {
			t.Helper()
			if err := tt.Click(s); err != nil {
				t.Fatalf("width %d %s %v %v", width, s, err, tt.Texts())
			}
			tt.Frame()
		}
		click("待处理 1")
		if tt.HasText(b.view.Project) {
			t.Fatal("filter still shows idle host")
		}
		click(a.view.Project + " · 工具审批")
		click("仅允许一次")
		if a.pending == nil || a.pending.Target != "one" || a.busy {
			t.Fatal("confirmation missing")
		}
		click("取消")
		if a.pending != nil {
			t.Fatal("cancel failed")
		}
		click("拒绝")
		a.view.Work.Permission.ID = "two"
		tt.Frame()
		if a.pending != nil {
			t.Fatal("stale decision survived")
		}
	}
}

func TestMobileToolPreview(t *testing.T) {
	m, a, _ := pairedTask()
	a.tab, a.panel, a.ext, a.tool = settings, "extensions", "0", "create"
	w := a.view.Work
	w.Ready, w.Service = true, "0"
	w.Extensions = []link.Extension{{ID: "0", Address: "https://tasks.example", Name: "Tasks", Kind: "MCP"}}
	w.Tools = []link.Tool{{Name: "create"}}
	a.args = "[]"
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	if !tt.HasText("参数必须是 JSON 对象，最多 32 KB") {
		t.Fatal("invalid arguments not caught")
	}
	a.args = "{\n\"name\":\"demo\",\n\"tag\":\"private\",\n\"notify\":true\n}"
	tt.Frame()
	if err := tt.Click("调用工具"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pending == nil || !tt.HasText("Tasks · https://tasks.example") || a.pending.Text != a.args || !tt.HasText(a.args) || a.busy {
		t.Fatal("incomplete confirmation", tt.Texts())
	}
}

func TestToolLanguages(t *testing.T) {
	m, a, _ := pairedTask()
	a.view.Work.Permission = &link.ToolRequest{ID: "t", Kind: "edit", Title: "example", Input: "schedule.go"}
	a.permissionUntil = time.Now().Add(time.Minute)
	tt := ui.NewTester(m.View, 360, 720)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		for _, label := range []string{"拒绝", "仅允许一次"} {
			b, ok := tt.Find(locale.Text(lang, label))
			if !ok || b.W < 26 || b.H < 40 || b.X < 0 || b.X+b.W > 361 || b.Y+b.H > 721 {
				t.Errorf("%s %s unreachable %+v", lang, label, b)
			}
		}
	}
}

func TestInboxUrgencyAndIsolation(t *testing.T) {
	m, a, b := pairedTask()
	m.selected = nil
	a.view.CanConfirm = false
	for i, h := range m.hosts {
		h.view.State = "running"
		h.view.Work.Permission = &link.ToolRequest{ID: "tool", Title: h.view.Project}
		h.permissionUntil = time.Now().Add(time.Minute - time.Duration(i)*time.Second*40)
	}
	a.view.Work.Offer = &link.DraftOffer{ID: "one", Member: "owner", Text: "private"}
	a.view.Work.Cluster = &link.Cluster{Tasks: []link.Activity{{ID: "job", Retry: true}}}
	items := m.inbox()
	if len(items) != 4 || items[0].h != b || items[1].h != a || items[2].kind != inboxPool || items[3].kind != inboxDraft {
		t.Fatalf("incorrect order: %+v", items)
	}
	b.view.Work.Permission.ID = "next"
	m.openInboxItem(items[0])
	if m.selected != nil {
		t.Fatal("stale row followed a different request")
	}
	b.permissionUntil = time.Now().Add(-time.Second)
	if b.pendingItem() || b.attention() {
		t.Fatal("expired request still counted")
	}
	a.rechecking = true
	if len(m.inbox()) != 0 {
		t.Fatal("unverified host counted")
	}
	a.rechecking = false
	m.openInboxItem(items[3])
	if m.selected != a || a.tab != chat || a.claim != nil || a.pending != nil || a.busy {
		t.Fatal("draft navigation changed host state")
	}
	m.openInboxItem(items[2])
	if a.panel != "pool" || a.focusedTask != "job" || a.busy {
		t.Fatal("did not focus interrupted job safely")
	}
	a.view.Work.Alerts = []link.Alert{{State: "approval", ID: "resolved", Decision: "allowOnce", Request: "tool"}}
	m.followAlert(a, "resolved")
	if a.panel != "alerts" || a.pending != nil {
		t.Fatal("handled notification reopened a live request")
	}
}

func TestApprovalReconcilesExactNotification(t *testing.T) {
	_, h, _ := pairedTask()
	w := h.view.Work
	w.Permission = &link.ToolRequest{ID: "ask"}
	w.Alerts = []link.Alert{{ID: "original", Request: "ask", State: "approval"}}
	h.confirm(link.Operation{Kind: "allowOnce", Target: "ask"})
	next := h.view
	next.Work = &link.Workbench{Revision: w.Revision, Permission: &link.ToolRequest{ID: "other"}, PermissionMillis: 40000, Alerts: []link.Alert{
		{ID: "different", State: "approval", Decision: "allowOnce"},
		{ID: "original", State: "approval", Decision: "denyOnce"},
	}}
	h.syncDesk(next)
	if h.pending != nil || h.notice != "已拒绝" {
		t.Fatalf("wrong outcome %+v %q", h.pending, h.notice)
	}
}

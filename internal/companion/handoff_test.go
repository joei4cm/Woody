package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func pairedTask() (*Model, *host, *host) {
	makeHost := func(project, endpoint, name string) *host {
		w := &link.Workbench{Ready: true, CanChat: true, Revision: "a", Member: "owner", Members: []link.Member{{ID: "owner", Name: name, Reader: true}}}
		return &host{client: link.Client{Endpoint: "https://" + endpoint}, next: time.Now().Add(time.Hour), view: link.Snapshot{Project: project, Agent: name, Version: "1", Control: true, State: "repo-open", Work: w}}
	}
	a := makeHost("Atlas", "studio.ts.net", "Lin · Claude Code")
	b := makeHost("Orbit", "home.ts.net", "Kai · Codex")
	a.view.Goal = "核对移动端与桌面端的日程冲突规则"
	a.view.State = "planned"
	a.view.CanConfirm = true
	a.view.Work.Ready = false
	a.tab = task
	m := &Model{hosts: []*host{a, b}, selected: a}
	return m, a, b
}

func TestHostHandoff(t *testing.T) {
	for _, width := range []int{360, 390, 1024} {
		m, a, b := pairedTask()
		m.panels.Input.Hidden = true
		a.view.Diff = "private diff"
		a.view.Goal += " sk-testsecret123456789"
		a.formFor().text = "private draft"
		tt := ui.NewTester(func(c *ui.Context) {
			// Host switching requests an immediate refresh in production.
			b.next = time.Now().Add(time.Hour)
			m.View(c)
		}, width, 844)
		tt.Frame()
		for _, s := range []string{"在另一台主机起草", "Orbit · home.ts.net", "前往对话"} {
			if m.selected != a || b.formFor().text != "" {
				t.Fatal("premature transfer")
			}
			if s != "在另一台主机起草" && tt.HasText("确认计划") {
				t.Fatal("ambiguous handoff approval")
			}
			if err := tt.Click(s); err != nil {
				t.Fatalf("width %d: %v %v", width, err, tt.Texts())
			}

			tt.Frame()
		}
		f := b.formFor()
		if m.panels.Input.Hidden || m.selected != b || b.tab != chat || !strings.Contains(f.text, "核对移动端") || strings.Contains(f.text, "private") || strings.Contains(f.text, "testsecret") || f.mode != "ask" || b.pending != nil || b.busy || f.path != "" || a.formFor().text != "private draft" {
			t.Fatal("unsafe handoff")
		}
	}
}
func TestHostHandoffInvalidation(t *testing.T) {
	for name, invalidate := range map[string]func(*host, *host){
		"source revoked": func(a, b *host) { a.expired = true },
		"source changed": func(a, b *host) { a.view.Goal += " " },
		"target offline": func(a, b *host) { b.problem = "offline" },
		"target revoked": func(a, b *host) { b.view.Work = nil },
		"read only":      func(a, b *host) { b.view.Control = false },
		"target changed": func(a, b *host) { b.view.Work.Revision = "b" },
		"member":         func(a, b *host) { b.view.Work.Member = "changed" },
		"group":          func(a, b *host) { b.view.Work.InRoom = true },
		"conflict":       func(a, b *host) { b.view.Work.Conflict = true },
		"draft":          func(a, b *host) { b.formFor().text = "keep" },
		"attachment":     func(a, b *host) { b.formFor().path = "file" },
		"pending":        func(a, b *host) { b.pending = &link.Operation{} },
	} {
		t.Run(name, func(t *testing.T) {
			m, a, b := pairedTask()
			p := previewHandoff(a, b, "")
			if p.to != b {
				t.Fatal("no preview")
			}
			invalidate(a, b)
			if m.stageHandoff(p) || m.selected != a {
				t.Fatal("stale preview applied")
			}
			if name == "draft" && b.formFor().text != "keep" {
				t.Fatal("draft overwritten")
			}
		})
	}
}

func TestDeviceDraftPreview(t *testing.T) {
	for _, width := range []int{340, 390, 1024} {
		m, _, h := pairedTask()
		m.selected = h
		w := h.view.Work
		w.DraftInbox = "ready"
		f := h.formFor()
		f.text = "Keep the reading list in sync"
		f.quote = "private reply"
		f.path = "private path"
		f.options = "all"
		tt := ui.NewTester(m.View, width, 790)
		tt.Frame()
		if err := tt.Click("交给桌面继续"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		o := h.pending
		if o == nil || o.Kind != "handoff" || !o.Confirmed || o.Target != w.Member || o.Text != f.text || o.Path != "" || o.Quote != "" || h.busy || !tt.HasText(f.text) {
			t.Fatal("preview should only stage visible plain text")
		}
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if h.pending != nil || h.busy || f.text != o.Text {
			t.Fatal("cancel changed the draft")
		}
		h.confirm(*o)
		stale := *w
		stale.Revision = "new"
		next := h.view
		next.Work = &stale
		h.syncDesk(next)
		if h.pending != nil {
			t.Fatal("stale mobile confirmation survived")
		}
		h.completed(*o, f)
		if f.text != o.Text || f.quote != "private reply" || f.path != "private path" {
			t.Fatal("lost local draft")
		}
		w.DraftInbox = "pending"
		if h.canOfferDraft(f) {
			t.Fatal("duplicate handoff")
		}
		w.DraftInbox = ""
		if h.canOfferDraft(f) {
			t.Fatal("handoff to older host")
		}
	}
}

func TestResumeHistoryAcrossTabs(t *testing.T) {
	for _, width := range []int{360, 1024} {
		m, a, h := pairedTask()
		m.selected = h
		h.history = "协作板"
		h.tab = task
		h.focusedTask = "id"
		h.filter = "Iris"
		w := h.view.Work
		w.Tasks = []link.Task{{ID: "id", Goal: "Review sync", Owner: "Iris", State: "running"}}
		w.CurrentTask = "id"
		h.view.Goal = "Review sync"
		h.view.State = "running"
		w.Ready = false
		tt := ui.NewTester(m.View, width, 800)
		tt.Frame()
		click := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
		}
		click("对话")
		click("任务")
		if h.history != "协作板" || h.focusedTask != "id" || h.filter != "Iris" {
			t.Fatal("tab lost detail")
		}
		click("继续当前任务")
		if h.history != "" || h.armed != "" || h.pending != nil || h.busy {
			t.Fatal("live action should only navigate")
		}
		tt.Key(0, ui.KeyBack)
		tt.Frame()
		tt.Frame()
		if h.focusedTask != "id" {
			t.Fatal("missing return to detail")
		}
		click("对话")
		click("查看当前任务")
		if h.history != "" || h.tab != task {
			t.Fatal("shortcut pointed to history")
		}
		h.history = "协作板"
		h.focusedTask = "id"
		h.switchTab(chat)
		w.Tasks = nil
		h.switchTab(task)
		if h.history != "协作板" || h.focusedTask != "" {
			t.Fatal("reopened missing task")
		}
		h.switchTab(chat)
		h.view.CanConfirm = true
		h.switchTab(task)
		if h.history != "" || h.focusedTask != "" || a.resumeHistory != "" {
			t.Fatal("missed pending approval or leaked location")
		}
	}
}

func TestHistoryHandoff(t *testing.T) {
	m, a, b := pairedTask()
	a.history = "协作板"
	a.focusedTask = "archive"
	a.view.Work.Tasks = []link.Task{{ID: "archive", Goal: "Compare retries", State: "kept"}}
	p := previewHandoff(a, b, "archive")
	if p.goal != "Compare retries" {
		t.Fatal("used live goal")
	}
	a.view.Work.Tasks[0].Goal = "new"
	if m.stageHandoff(p) {
		t.Fatal("accepted changed task")
	}
	a.view.Work.Tasks[0].Goal = p.goal
	b.formFor().route.Node = "somewhere"
	if m.stageHandoff(p) {
		t.Fatal("routed through a third host")
	}
	b.formFor().route.Node = ""
	tt := ui.NewTester(func(c *ui.Context) { b.next = time.Now().Add(time.Hour); m.View(c) }, 390, 844)
	tt.Frame()
	for _, s := range []string{"在另一台主机起草", "Orbit · home.ts.net", "前往对话"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	if m.selected != b || b.formFor().text != p.goal || b.busy || a.focusedTask != "archive" {
		t.Fatal("missing draft or lost source")
	}
}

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
			p := previewHandoff(a, b)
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

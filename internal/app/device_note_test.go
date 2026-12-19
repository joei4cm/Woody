package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/link"
)

func TestProjectReturn(t *testing.T) {
	m := workspaceModel(t)
	m.newNotebook()
	m.draft = "personal draft"
	m.research.current.draft = "research draft"
	tt := ui.NewTester(m.View, 1100, 730)
	for _, dest := range []page{pageDM, pageBoard, pageDelivery, pageOverview} {
		m.page = dest
		m.boardQuery = "search text"
		tt.Frame()
		clickSave(t, tt, "会话视图")
		tt.Frame()
		if m.page != pageResearch {
			t.Fatal("notebook missing")
		}
		clickSave(t, tt, "项目视图")
		if m.page != dest || m.draft != "personal draft" || m.research.current.draft != "research draft" || m.boardQuery != "search text" {
			t.Fatalf("return to %v lost position, got %v", dest, m.page)
		}
	}
	m.page = pageBoard
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.page != pageResearch {
		t.Fatal("settings lost research")
	}
	tt.Key(ui.Cmd, ui.Key5)
	tt.Frame()
	if m.page != pageOverview {
		t.Fatal("explicit overview shortcut")
	}
	m.page = pageResearch
	m.projectRepo = "different repo"
	if m.projectDestination() != pageOverview {
		t.Fatal("restored another repository")
	}
}

func TestProjectLiveShortcut(t *testing.T) {
	m := workspaceModel(t)
	m.draft = "实现 Sub。"
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.sessionState() == core.StatePlanned })
	tt.Frame()
	clickSave(t, tt, "会话视图")
	tt.Frame()
	clickSave(t, tt, m.currentProjectName()+" · 已规划")
	if m.page != pageDM || m.sessionState() != core.StatePlanned {
		t.Fatal("navigation should not run the plan")
	}
}

func TestDeviceNote(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.draft = "desktop text"
	m.dispatchWorkgroup = true
	m.newNotebook()
	m.research.current.draft = "private notebook"
	m.page = pageResearch
	full := grantWork(t, m, true)
	other := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	v := fetchWork(t, full)
	if v.Work.DraftInbox != "ready" {
		t.Fatal("draft handoff unavailable")
	}
	op := link.Operation{Kind: "handoff", Target: v.Work.Member, Revision: v.Work.Revision, Text: "mobile notes", Confirmed: true}
	send := func(client link.Client, op link.Operation) error {
		return client.Send(t.Context(), link.Command{Op: &op})
	}
	for _, edit := range []func(*link.Operation){
		func(o *link.Operation) { o.Confirmed = false }, func(o *link.Operation) { o.Target = "other" },
		func(o *link.Operation) { o.Text = "sk-abcdefghijklmnopqrstuv12345678" }, func(o *link.Operation) { o.Node = "another" },
		func(o *link.Operation) { o.Text = strings.Repeat("a", 6001) }, func(o *link.Operation) { o.Path = "private.md" },
	} {
		bad := op
		edit(&bad)
		if send(full, bad) == nil {
			t.Fatalf("invalid note admitted: %s", bad.Target)
		}
	}
	if send(reader, op) == nil {
		t.Fatal("read only handoff")
	}
	if err := send(full, op); err != nil {
		t.Fatal(err)
	}
	if send(full, op) == nil {
		t.Fatal("accepted replay")
	}
	v = fetchWork(t, other)
	op.Revision = v.Work.Revision
	if v.Work.DraftInbox != "occupied" || send(other, op) == nil {
		t.Fatal("note overwritten")
	}
	v = fetchWork(t, full)
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), op.Text) || strings.Contains(string(raw), m.draft) || v.Work.DraftInbox != "pending" {
		t.Fatal("private text exposed")
	}
	if m.page != pageResearch || m.draft != "desktop text" || m.waiting != nil {
		t.Fatal("remote note interrupted desktop")
	}
	if m.canAppendNote(m.sharing.note) {
		t.Fatal("must not redirect an existing group draft")
	}
	m.dispatchWorkgroup = false
	tt := ui.NewTester(m.View, 1220, 800)
	tt.Frame()
	clickSave(t, tt, "设备草稿")
	tt.Frame()
	if !tt.HasText("mobile notes") {
		t.Fatal("preview missing")
	}
	clickSave(t, tt, "追加到草稿")
	if m.sharing.note != nil || m.page != pageDM || m.draft != "desktop text\nmobile notes" || m.research.current.draft != "private notebook" || m.waiting != nil || m.session.Task() != nil {
		t.Fatal("append changed the wrong state")
	}
	operate(t, full, link.Operation{Kind: "handoff", Target: op.Target, Text: "one more", Confirmed: true})
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SelectAgent("codex")
	if m.canAppendNote(m.sharing.note) {
		t.Fatal("note accepted by wrong member")
	}
	if err := m.sharing.host.Revoke(m.sharing.note.from); err != nil || m.sharing.note != nil {
		t.Fatal("revoke failed to clear note")
	}
}

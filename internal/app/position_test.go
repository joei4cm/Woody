package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/workspace"
)

func returnPosition(c link.Client, t *testing.T, w *link.Workbench, p link.Position) error {
	t.Helper()
	return c.Send(t.Context(), link.Command{Op: &link.Operation{Kind: "position", Position: &p, Revision: w.Revision, Confirmed: true}})
}

func TestPositionConversation(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.page = pageDM
	for i := range 23 {
		m.thread().turns = append(m.thread().turns, turn{Question: fmt.Sprint("Q", i), Answer: fmt.Sprint("A", i)})
	}
	m.draft = "private changes"
	c := grantWork(t, m, true)
	other := grantWork(t, m, true)
	reader := grantWork(t, m, false)
	d := m.sharing.host.Devices()[0]
	tt := ui.NewTester(m.View, 960, 720)
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "设备连接", "跨设备接续", deviceLabel(d))
	w := fetchWork(t, c).Work
	if w.Position == nil || !w.Position.Matches(w) || w.Position.Kind != "chat" || w.MessageBase != 6 || w.PositionID == "" {
		t.Fatalf("missing position %+v %s", w.Position, m.sharing.positionProblem)
	}
	if fetchWork(t, other).Work.Position != nil || returnPosition(reader, t, w, *w.Position) == nil {
		t.Fatal("wrong grant")
	}
	old := *w.Position
	p := link.Position{Kind: "chat", Target: w.Conversation(), Stamp: w.Messages[2].Anchor}
	m.sharing.open = false
	m.page = pageOverview
	if err := returnPosition(c, t, w, p); err != nil {
		t.Fatal(err)
	}
	if m.page != pageOverview || m.draft != "private changes" || fetchWork(t, c).Work.Revision != w.Revision {
		t.Fatal("arrival moved the desktop or invalidated a pending action")
	}
	n := m.sharing.receivedPositions[d]
	if !m.resumePosition(d, n) || m.resumePosition(d, n) || m.page != pageDM || m.sharing.chatPoint.Jump != 9 {
		t.Fatal("not positioned on original message")
	}
	tt.Frame()
	tt.Frame()
	if m.sharing.chatPoint.Jump != 0 || m.draft != "private changes" {
		t.Fatal("message hidden or text lost")
	}
	m.thread().turns = append(m.thread().turns, turn{Question: "later", Answer: "reply"})
	if !p.Matches(fetchWork(t, c).Work) {
		t.Fatal("new reply displaced the bookmark")
	}
	m.SelectAgent("codex")
	if w = fetchWork(t, c).Work; w.Position != nil || returnPosition(c, t, w, old) == nil {
		t.Fatal("crossed threads")
	}
}

func TestPositionRecord(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	m.taskRecords = []workspace.TaskRecord{{ID: "first", Description: "One", ProjectID: m.currentProjectID}, {ID: "other", Description: "Two", ProjectID: m.currentProjectID}}
	m.showRecord("first")
	c := grantWork(t, m, true)
	d := m.sharing.host.Devices()[0]
	m.sendPosition(d)
	w := fetchWork(t, c).Work
	if w.Position == nil || w.Position.Target != "first" {
		t.Fatal("missing record")
	}
	p := link.Position{Kind: "delivery", Target: "other"}
	if err := returnPosition(c, t, w, p); err != nil {
		t.Fatal(err)
	}
	if m.boardDetail != "first" || !m.resumePosition(d, m.sharing.receivedPositions[d]) || m.boardDetail != "other" {
		t.Fatal("record navigation")
	}
	if err := returnPosition(c, t, w, p); err != nil {
		t.Fatal(err)
	}
	m.taskRecords = nil
	if m.resumePosition(d, m.sharing.receivedPositions[d]) || fetchWork(t, c).Work.Position != nil {
		t.Fatal("opened deleted record")
	}
	if err := c.Disconnect(t.Context()); err != nil || len(m.sharing.receivedPositions) != 0 {
		t.Fatal("retained revoked device")
	}
}

func TestPositionReview(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	c := grantWork(t, m, true)
	d := m.sharing.host.Devices()[0]
	operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "implement Sub"})
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	m.mu.Lock()
	m.page = pageDM
	m.sendPosition(d)
	m.mu.Unlock()
	v := fetchWork(t, c)
	if v.Work.Position == nil || v.Work.Position.Kind != "plan" || !v.CanConfirm {
		t.Fatal("missing plan")
	}
	if err := returnPosition(c, t, v.Work, *v.Work.Position); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	opened := m.resumePosition(d, m.sharing.receivedPositions[d])
	m.mu.Unlock()
	if !opened || m.sessionState() != core.StatePlanned {
		t.Fatal("plan ran or failed to open")
	}
	if err := c.Send(t.Context(), link.Command{Action: link.Confirm, Version: v.Version}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	w := fetchWork(t, c).Work
	if w.Position != nil || w.Review == nil || len(w.Review.Files) == 0 {
		t.Fatal("plan survived execution")
	}
	if len(w.Review.Changes) == 0 {
		t.Fatal("missing navigation in device review")
	}
	for _, pt := range w.Review.Changes {
		pos := link.Position{Kind: "diff", Target: w.CurrentTask, Stamp: w.Review.PatchID, Page: pt.Page, Line: pt.Row}
		m.mu.Lock()
		name, row := m.patchPosition(w, &pos, false)
		m.mu.Unlock()
		if !pos.Matches(w) || name != w.Review.Files[pt.File] || row <= 0 {
			t.Fatalf("device location did not resolve to desktop review: %+v %q %d", pt, name, row)
		}
	}
	file := w.Review.Files[len(w.Review.Files)-1]
	m.mu.Lock()
	m.diffFile = file
	m.sendPosition(d)
	m.diffFile = ""
	m.mu.Unlock()
	w = fetchWork(t, c).Work
	if w.Position == nil || w.Position.Kind != "diff" || w.Position.Line < 1 {
		t.Fatalf("missing diff %+v", w.Position)
	}
	p := *w.Position
	p.Line += 2
	if err := returnPosition(c, t, w, p); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	opened = m.resumePosition(d, m.sharing.receivedPositions[d])
	m.mu.Unlock()
	if !opened || m.diffFile != file || m.sessionState() != core.StateReviewing || m.confirmKeep || m.confirmRevert {
		t.Fatal("diff resume changed the review")
	}
	p.Line = 9999
	if returnPosition(c, t, w, p) == nil {
		t.Fatal("opened bogus row")
	}
	operate(t, c, link.Operation{Kind: "revert", Confirmed: true})
	if fetchWork(t, c).Work.Position != nil {
		t.Fatal("review survived rollback")
	}
}

func TestPositionRoom(t *testing.T) {
	m := collaborationModel(t)
	m.inRoom = true
	m.page = pageDM
	room := m.groupRoom()
	room.draft = "never shared"
	room.posts = []post{{Name: "我", Text: "review"}, {ID: "provider:qa", Name: "Iris", Text: "tests"}}
	c := grantWork(t, m, true)
	d := m.sharing.host.Devices()[0]
	m.sharing.chatPoint.Visible = 2
	m.sendPosition(d)
	w := fetchWork(t, c).Work
	if w.Position == nil || w.Position.Target != "room/"+w.Group || w.Position.Stamp != w.Messages[1].Anchor {
		t.Fatal("room position missing")
	}
	if err := returnPosition(c, t, w, *w.Position); err != nil {
		t.Fatal(err)
	}
	room.query = "filter"
	m.page = pageBoard
	if !m.resumePosition(d, m.sharing.receivedPositions[d]) || m.page != pageDM || room.query != "" || room.draft != "never shared" || m.sharing.chatPoint.Jump != 2 {
		t.Fatal("room handoff modified a draft or kept a filter")
	}
	m.inRoom = false
	if fetchWork(t, c).Work.Position != nil {
		t.Fatal("room marker followed a private chat")
	}
}

func TestOverviewInboxOnlyNavigates(t *testing.T) {
	m := workspaceModel(t)
	m.SelectAgent("fake")
	client := grantWork(t, m, true)
	v := fetchWork(t, client)
	d := m.sharing.host.Devices()[0]
	m.page = pageOverview
	m.draft = "local-only"
	m.sharing.addNote(&deviceNote{from: d, name: "pad", member: v.Work.Member, text: "device-only"})
	tt := ui.NewTester(m.View, 1180, 820)
	tt.Frame()
	if tt.HasText("device-only") {
		t.Fatal("unexpected private text on overview")
	}
	clickSave(t, tt, "跨设备接续")
	if !m.sharing.open || m.draft != "local-only" || m.sharing.note == nil {
		t.Fatal("opening the inbox must not accept a draft")
	}
}

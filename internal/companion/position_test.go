package companion

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestPositionRouting(t *testing.T) {
	m, a, b := pairedTask()
	m.selected = b
	w := b.view.Work
	w.SupportsPositions = true
	w.PositionID = "id"
	w.CurrentTask = "active"
	w.Tasks = []link.Task{{ID: "other", Goal: "Record"}}
	w.Messages = []link.Message{{Anchor: "first", Name: "Kai", Text: "first"}, {Anchor: "second", Name: "Kai", Text: "next"}}
	f := b.formFor()
	f.text = "stay local"
	f.search = "hidden"
	w.Position = &link.Position{Kind: "chat", Target: "dm/owner", Stamp: "first"}
	b.armed = link.Confirm
	if b.resumePosition("old") || !b.resumePosition("id") || b.tab != chat || f.search != "" || f.text != "stay local" || b.chatPoint.Jump != 1 || b.armed != "" {
		t.Fatal("incorrect chat")
	}
	w.Position = &link.Position{Kind: "board", Target: "other"}
	if !b.resumePosition("id") || b.history != "协作板" || b.focusedTask != "other" || b.tab != task || b.readingPosition() != *w.Position {
		t.Fatal("incorrect board")
	}
	w.Position = &link.Position{Kind: "task", Target: "active"}
	if !b.resumePosition("id") || b.focusedTask != "" || b.history != "" {
		t.Fatal("incorrect current task")
	}
	w.Permission = &link.ToolRequest{ID: "request"}
	w.Position = &link.Position{Kind: "tool", Target: "request"}
	if b.resumePosition("id") {
		t.Fatal("expired permission")
	}
	b.permissionUntil = time.Now().Add(time.Minute)
	if !b.resumePosition("id") || b.pending != nil || b.armed != "" || b.readingPosition() != *w.Position {
		t.Fatal("tool decision armed")
	}
	w.Permission.ID = "new"
	if b.resumePosition("id") {
		t.Fatal("replaced request opened")
	}
	w.Permission = nil
	w.PlanID = "plan"
	b.view.CanConfirm = true
	w.Position = &link.Position{Kind: "plan", Target: w.CurrentTask, Stamp: w.PlanID}
	if !b.resumePosition("id") || b.pending != nil || b.armed != "" || b.busy || a.tab != task {
		t.Fatal("implicit execution or host switch")
	}
	b.view.Control = false
	if b.resumePosition("id") || b.readingPosition().Kind != "" {
		t.Fatal("read only")
	}
}

func TestPositionUI(t *testing.T) {
	m, h, _ := pairedTask()
	w := h.view.Work
	w.SupportsPositions = true
	w.CurrentTask = "current"
	w.PlanID = "plan"
	w.PositionID = "new"
	w.Position = &link.Position{Kind: "plan", Target: w.CurrentTask, Stamp: w.PlanID}
	tt := ui.NewTester(m.View, 320, 660)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.5})
	tt.Frame()
	tt.Frame()
	if err := tt.Click("跨设备接续"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		for _, s := range []string{"从桌面接续", "发送位置到桌面", "关闭"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, s))
			r := b.Bounds
			if !ok || b.Offscreen || r.X < 0 || r.X+r.W > 321 || r.H < 48 || r.Y < 0 || r.Y+r.H > 661 {
				t.Errorf("%s %s: %v", tag, s, r)
			}
		}
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if h.positionMenu || h.tab != task || h.pending != nil || h.busy {
		t.Fatal("back should only close menu")
	}
}

func TestPositionReconnect(t *testing.T) {
	var lock sync.Mutex
	var actions []link.Operation
	msg := make([]link.Message, 25)
	for i := range msg {
		msg[i] = link.Message{Name: "Kai", Text: fmt.Sprintf("reply %d", i), Anchor: fmt.Sprint(i)}
	}
	w := link.Workbench{Revision: "rev", Member: "kai", CanChat: true, Ready: true, SupportsPositions: true, Messages: msg, PositionID: "start", Position: &link.Position{Kind: "chat", Target: "dm/kai", Stamp: "6"}}
	server, err := link.Listen(&lock, func() link.Snapshot {
		return link.Snapshot{Version: "one", Project: "atlas", Agent: "Kai", State: "repo-open"}
	}, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); server.Close() }()
	server.WorkView = func(link.Snapshot) *link.Workbench { copy := w; return &copy }
	server.WorkAction = func(_ *link.Device, o link.Operation) error { actions = append(actions, o); return nil }
	server.InviteFull()
	client, err := link.Pair(t.Context(), server.Address, server.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	v, err := client.Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	h := &host{view: v, client: client, next: time.Now().Add(time.Hour)}
	h.tab = task
	m := &Model{selected: h, hosts: []*host{h}}
	tt := ui.NewTester(m.View, 390, 772)
	click := func(name string) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for range 300 {
			m.mu.Lock()
			done := !h.busy && !h.diffView.loading
			m.mu.Unlock()
			if done {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Frame()
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	}
	lock.Lock()
	w.PositionID = "replacement"
	lock.Unlock()
	click("从桌面接续")
	if h.tab != task || h.notice == "" {
		t.Fatal("opened a replacement position from a stale card")
	}
	click("从桌面接续")
	if h.tab != chat || h.seenPosition != "replacement" || h.chatPoint.Visible != 7 {
		t.Fatalf("wrong reading position %d tab=%d", h.chatPoint.Visible, h.tab)
	}
	click("对话选项")
	click("跨设备接续")
	click("发送位置到桌面")
	lock.Lock()
	if len(actions) != 1 || actions[0].Kind != "position" || actions[0].Position == nil || actions[0].Position.Stamp != "6" || actions[0].Text != "" {
		lock.Unlock()
		t.Fatal("incorrect return operation", actions)
	}
	w.Review = &link.Review{Files: []string{"a.go"}, PatchID: "p", Round: 2, RoundDiff: "first", RoundPages: 2, Diff: "diff", Pages: 1}
	w.CurrentTask = "active"
	w.PositionID = "diff"
	w.Position = &link.Position{Kind: "diff", Target: "active", Stamp: "p", RoundOnly: true, Page: 2, Line: 51}
	server.GitHub = func(_ *link.Device, q link.GitHubRequest) (link.GitHubView, error) {
		if q.Base != "round" || q.Number != 2 || q.Body != "rev" {
			t.Error("wrong patch page")
		}
		return link.GitHubView{Patch: strings.Repeat("+before\n", 50) + "+landmark\n" + strings.Repeat("+after\n", 80), DiffPages: 2}, nil
	}
	lock.Unlock()
	h.view, err = client.Fetch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	click("从桌面接续")
	for range 300 {
		tt.Frame()
		m.mu.Lock()
		done := !h.diffView.loading
		m.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	tt.Frame()
	if h.tab != task || !h.round || h.diffView.page != 2 || h.jumpPatch != nil || h.patchPoint.Visible != 51 || h.readingPosition().Kind != "diff" {
		t.Fatalf("wrong patch position page=%d line=%d err=%v", h.diffView.page, h.patchPoint.Visible, h.diffView.problem)
	}
}

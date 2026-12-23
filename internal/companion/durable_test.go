package companion

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

func TestDurablePhone(t *testing.T) {
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", Project: "Atlas", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	receipt := ""
	srv.SaveTrusted = func([]link.TrustedDevice) error { return nil }
	srv.WorkView = func(link.Snapshot) *link.Workbench {
		return &link.Workbench{Studio: &link.StudioView{Canvas: &link.CanvasSlot{}, Live: &link.LiveCanvas{ID: "room"}}, Node: "node", Member: "owner", CanChat: true, Ready: true, SupportsPositions: true, Revision: "1", Tasks: []link.Task{{ID: "item"}}, TakenDraft: receipt}
	}
	srv.WorkAction = func(*link.Device, link.Operation) error { t.Error("replayed a command"); return nil }
	srv.InviteTrusted(true)
	client, err := link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	vault, dir := &memoryVault{}, t.TempDir()
	start := func() (*Model, *host) {
		m := New()
		m.LoadAppearance(dir)
		m.credentials.vault = vault
		h := &host{client: client}
		m.hosts = []*host{h}
		m.credentials.preferred = h
		m.selectHost(h)
		if len(h.forms) != 0 {
			t.Fatal("exposed before authentication")
		}
		m.mu.Lock()
		m.poll(h, "")
		m.mu.Unlock()
		for range 500 {
			m.mu.Lock()
			done := !h.busy
			m.mu.Unlock()
			if done {
				return m, h
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("poll timeout")
		return nil, nil
	}
	m, h := start()
	if h.recovery.store == nil {
		t.Fatalf("missing store %s", h.problem)
	}
	h.formFor().text = "phone"
	h.studio.draft = "private checklist"
	h.openCanvas()
	h.studio.canvas.editor.graph.Starter(2, "first shot")
	secondID := h.studio.canvas.editor.graph.Nodes[1].ID
	h.studio.canvas.editor.graph.Selected = secondID
	h.studio.canvas.observe(time.Now())
	h.studio.canvas.review = h.view.Work.Studio.Canvas
	h.studio.joinLive(h.view.Work.Studio.Live)
	l := h.studio.activeLive()
	live := liveDemo()
	l.accept(liveReply{data: live})
	l.editor.graph.Nodes[0].Text = "offline"
	l.observe(time.Now())
	l.review = l.current.Slot
	m.Suspend()
	m, h = start()
	if h.panel != "studio" || !h.studio.canvas.open || !h.studio.canvas.dirty || h.studio.canvas.editor.graph.Selected != secondID || h.studio.canvas.editor.graph.Nodes[0].Text != "first shot" || h.studio.canvas.review != nil || h.outstanding != nil {
		t.Fatal("draft must reopen after authorization without reviving execution")
	}

	l = h.studio.activeLive()
	if l == nil || l.review != nil || !l.readFirst || !l.dirty || l.editor.graph.Nodes[0].Text != "offline" || !sameCanvas(l.original, live.Slot.Graph) {
		t.Fatal("lost offline merge ancestor or restored authorization")
	}
	changed := nextLive(live, "two")
	changed.Slot.Graph.Nodes[1].Text = "desktop"
	l.accept(liveReply{data: changed})
	if l.editor.graph.Nodes[0].Text != "offline" || l.editor.graph.Nodes[1].Text != "desktop" || len(l.conflicts) > 0 {
		t.Fatal("reconnect merge")
	}
	h.studio.leaveLive()
	h.goTo(task)
	h.history, h.focusedTask, h.armed = "协作板", "item", link.Confirm
	h.claim = &draftClaim{offer: link.DraftOffer{ID: "one", Member: "owner", Text: "desktop"}, local: "phone"}
	m.Suspend()
	if h.armed != "" {
		t.Fatal("kept armed decision")
	}
	lock.Lock()
	receipt = "one"
	lock.Unlock()
	m, h = start()
	if h.studio.draft != "private checklist" {
		t.Fatal("lost workflow draft")
	}
	if h.tab != task || h.focusedTask != "item" || h.formFor().text != "phone\ndesktop" || h.claim != nil {
		t.Fatalf("receipt or location lost %v %s %q", h.tab, h.focusedTask, h.formFor().text)
	}
	h.claim = &draftClaim{offer: link.DraftOffer{ID: "two", Member: "owner", Text: "other"}, local: h.formFor().text}
	h.formFor().text += " edits"
	h.problem = "offline"
	m.Suspend()
	lock.Lock()
	receipt = "two"
	lock.Unlock()
	m, h = start()
	if h.formFor().text != "phone\ndesktop edits" || h.recovery.variant == nil || h.recovery.variant.Text != "other" {
		t.Fatal("lost concurrent edits")
	}
	m.Suspend()
	m, h = start()
	if h.recovery.variant == nil || h.formFor().text != "phone\ndesktop edits" {
		t.Fatal("unresolved conflict lost")
	}
	store := h.recovery.store
	lock.Lock()
	err = srv.Revoke(srv.Devices()[0])
	lock.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	_, h = start()
	if !h.expired || len(h.forms) != 0 || store.Load(&phoneCheckpoint{}) == nil {
		t.Fatal("revoked grant kept data")
	}
}

func TestDurableConflictUI(t *testing.T) {
	m, _, h := pairedTask()
	m.selectHost(h)
	h.next = time.Now().Add(time.Hour)
	f := h.formFor()
	f.text = "phone edits"
	h.recovery.variant = &link.DraftOffer{Member: h.view.Work.Member, Text: strings.Repeat("desktop ", 300)}
	tt := ui.NewTester(m.View, 320, 640)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.5})
	tt.Frame()
	tt.Frame()
	if err := tt.Click("恢复副本"); err != nil {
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
		for _, label := range []string{"追加到草稿", "删除副本", "关闭"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, label))
			r := b.Bounds
			if !ok || b.Offscreen || r.X < 0 || r.X+r.W > 321 || r.H < 48 || r.Y < 0 || r.Y+r.H > 641 {
				t.Errorf("%s %s: %v", tag, label, r)
			}
		}
	}
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if err := tt.Click("追加到草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if h.recovery.variant != nil || !strings.HasPrefix(f.text, "phone edits\ndesktop") || h.busy {
		t.Fatal("conflict resolution")
	}
}

func TestDurableWakePrivacy(t *testing.T) {
	m, _, h := pairedTask()
	m.selectHost(h)
	h.formFor().text = "private input"
	h.pending = &link.Operation{Kind: "approve"}
	h.armed = link.Confirm
	m.Suspend()
	tt := ui.NewTester(m.View, 390, 780)
	tt.Frame()
	if fullAccess(h) || h.pending != nil || h.armed != "" || tt.HasText("private input") {
		t.Fatal("suspended workspace exposed")
	}
	m.Wake()
	h.next = time.Now().Add(time.Hour)
	tt.Frame()
	tt.Frame()
	if fullAccess(h) || tt.HasText("private input") || !tt.HasText("正在连接…") {
		t.Fatal("old snapshot unlocked before fresh authorization")
	}
}

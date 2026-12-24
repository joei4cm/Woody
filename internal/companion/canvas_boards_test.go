package companion

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
)

func mobileBoards() (*Model, *host, *link.StudioView, *canvasLive) {
	m, h := uxStudio()
	h.client.Endpoint = ""
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{Version: "private"}
	v.MultiCanvas = true
	v.Boards = []link.LiveCanvas{{ID: "room", Name: "松林 · 清晨分镜", Version: "one", Author: "Woody"}, {ID: "other", Name: "海岸 · 夜色", Version: "x", Author: "Studio iPad"}}
	v.Live = &v.Boards[0]
	h.openCanvas()
	base := liveDemo()
	base.Name = v.Boards[0].Name
	base.Editors = []link.CanvasEditor{{Name: "Studio iPad", Node: base.Slot.Graph.Nodes[1].ID, Color: 1}, {Name: "Woody", Node: base.Slot.Graph.Nodes[2].ID, Color: 2}}
	h.studio.joinLive(v.Live)
	l := h.studio.activeLive()
	l.accept(liveReply{data: base})
	l.readFirst = false
	return m, h, v, l
}

func mobileHistory(l *canvasLive) boardBrowser {
	at := time.Date(2026, 6, 20, 14, 23, 18, 0, time.Local)
	g := l.current.Slot.Graph.Clone()
	g.Nodes[1].Text = "湖面起雾，白鹭从林间飞过。"
	return boardBrowser{page: "history", room: l.current.ID, version: l.current.Version, history: []link.CanvasRevision{
		{Version: "old", Author: "Studio iPad", Created: at, Nodes: len(g.Nodes)},
		{Version: "earlier", Author: "Woody", Created: at.Add(-7 * time.Minute), Nodes: 3, RestoredFrom: "initial"},
		{Version: "initial", Author: "Woody", Created: at.Add(-15 * time.Minute), Nodes: 1},
	}, preview: &link.CanvasSlot{Version: "old", Graph: g}}
}

func TestCanvasBoardsUI(t *testing.T) {
	m, h, v, l := mobileBoards()
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	if l.trackNode(time.Now()) != 0 {
		t.Fatal("initial position was advertised as an edit")
	}
	testui.Capture(t, tt, "boards-phone")
	tap("切换画布")
	testui.Capture(t, tt, "boards-menu")
	tap("定位节点 · Studio iPad")
	if !l.editor.plane.manual || l.editor.graph.Selected != l.current.Editors[0].Node || l.trackNode(time.Now()) != 0 || l.dirty {
		t.Fatal("locator mutated graph or published own position")
	}
	tap("切换画布")
	tap("海岸 · 夜色")
	if h.studio.activeLive() == nil || h.studio.activeLive().current.ID != "other" || h.studio.activeLive().initialized {
		t.Fatal("board did not open separately")
	}
	tap("切换画布")
	tap("松林 · 清晨分镜")
	if h.studio.activeLive() != l || !l.editor.plane.manual || !l.readFirst {
		t.Fatal("lost camera or skipped refresh")
	}
	l.readFirst = false
	h.studio.browser = mobileHistory(l)
	frame()
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "boards-history-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("恢复此版本")
	b := &h.studio.browser
	if !b.armed || h.busy {
		t.Fatal("restore not guarded by confirmation", tt.Texts())
	}
	testui.Capture(t, tt, "boards-restore-phone")
	v.Boards[0].Version = "newer"
	frame()
	if _, ok := b.restore(v, l); ok || b.armed {
		t.Fatal("stale confirmation survived")
	}
	tap("返回")
	if b.preview != nil || b.page != "history" {
		t.Fatal("back should return to list")
	}
	tap("返回")
	if b.page != "" || h.studio.activeLive() != l {
		t.Fatal("back lost working graph")
	}
}

func TestCanvasBoardsSessions(t *testing.T) {
	_, h, v, l := mobileBoards()
	s := &h.studio
	l.editor.graph.Nodes[0].Text = "unsent"
	l.observe(time.Now())
	l.editor.plane.manual = true
	l.editor.plane.zoom = 1.4
	l.editor.plane.center.X = 133
	s.joinLive(&v.Boards[1])
	other := s.activeLive()
	data := nextLive(liveDemo(), "x")
	data.ID = "other"
	other.accept(liveReply{data: data})
	other.editor.graph.Nodes[0].Text = "second"
	other.observe(time.Now())
	if len(other.undo) != 1 || len(l.undo) != 1 || s.parked["room"] != l || len(l.current.Editors) != 0 {
		t.Fatal("undo or presence leaked")
	}
	d, ok := l.checkpoint()
	e, ok2 := other.checkpoint()
	if !ok || !ok2 {
		t.Fatal("checkpoint")
	}
	state := phoneCheckpoint{Live: e, LiveActive: true, Parked: []*liveCheckpoint{d}}
	var restarted mobileStudio
	restarted.recoverBoards(v, &state)
	if restarted.activeLive() == nil || restarted.activeLive().current.ID != "other" || restarted.activeLive().editor.graph.Nodes[0].Text != "second" {
		t.Fatal("did not recover second room")
	}
	restarted.joinLive(v.Live)
	a := restarted.activeLive()
	if !a.dirty || !a.readFirst || a.editor.graph.Nodes[0].Text != "unsent" || !a.editor.plane.manual || a.editor.plane.zoom != 1.4 || a.editor.plane.center.X != 133 {
		t.Fatal("lost parked work or camera")
	}
	restarted.browser = mobileHistory(l)
	v.Boards = v.Boards[1:]
	restarted.authorizeBoards(v)
	if restarted.live != nil || restarted.browser.page != "" || restarted.parked["other"] == nil {
		t.Fatal("revocation pruned wrong editor")
	}
	restarted.authorizeBoards(nil)
	if len(restarted.parked) != 0 {
		t.Fatal("kept unauthorized drafts")
	}
}

func TestCanvasBoardsIntent(t *testing.T) {
	_, _, _, l := mobileBoards()
	now := time.Now()
	l.markInteraction(now, false, "", 0)
	if l.trackNode(now) != 0 {
		t.Fatal("default selection")
	}
	l.editor.graph.Nodes[0].Text = "input"
	l.markInteraction(now, false, "", 0)
	if l.trackNode(now) != l.editor.graph.Selected || l.trackNode(now.Add(6*time.Second)) != 0 {
		t.Fatal("editing should be temporary")
	}
	l.observe(now)
	l.editor.plane.moving = true
	l.markInteraction(now.Add(8*time.Second), false, "", 0)
	if l.trackNode(now.Add(10*time.Second)) == 0 {
		t.Fatal("drag ended early")
	}
	l.pause()
	if l.trackNode(now.Add(10*time.Second)) != 0 {
		t.Fatal("pause did not end editing")
	}
}

func TestCanvasBoardsForms(t *testing.T) {
	_, h, v, l := mobileBoards()
	b := &h.studio.browser
	*b = mobileHistory(l)
	op, ok := b.restore(v, l)
	if !ok || op.Mode != "canvas-live-restore" || op.Peer != "room" || op.Target != "one" || op.Text != "old" {
		t.Fatal("wrong restore", op)
	}
	l.dirty = true
	if _, ok = b.restore(v, l); ok {
		t.Fatal("restore over unsent changes")
	}
	*b = boardBrowser{page: "rename", room: "other", name: "New name", originalName: v.Boards[1].Name, version: "x"}
	op, ok = b.rename(v)
	if !ok || op.Text != "New name" || op.Target != "x" || op.Peer != "other" {
		t.Fatal("wrong rename", op)
	}
	v.Boards[1].Name = "someone else"
	if _, ok = b.rename(v); ok {
		t.Fatal("stale rename")
	}
	for _, name := range []string{v.Boards[0].Name, "a\u202eb", "a\nb"} {
		*b = boardBrowser{page: "new", name: name}
		if _, ok = b.rename(v); ok {
			t.Fatal("unsafe or duplicate name")
		}
	}
	*b = boardBrowser{page: "new", name: "  Sunrise "}
	op, ok = b.rename(v)
	if !ok || op.Text != "Sunrise" || op.Mode != "canvas-live-create" {
		t.Fatal("bad create")
	}
	v.Boards = append(v.Boards, link.LiveCanvas{ID: "new", Name: "Sunrise", Version: "three"})
	h.studio.didEditBoard(v, op)
	if h.studio.activeLive().current.ID != "new" || h.studio.activeLive().initialized || h.studio.parked["room"] != l {
		t.Fatal("new editor not independent")
	}
}

func TestCanvasBoardsLargeType(t *testing.T) {
	m, _, _, _ := mobileBoards()
	tt := ui.NewTester(m.View, 320, 710)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		for _, label := range []string{"切换画布", "退出协作", "版本历史", "适应画布", "预览"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, label))
			r := b.Bounds
			if !ok || r.W < 47.99 || r.H < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
				t.Errorf("%s %s %+v", lang, label, r)
			}
		}
	}
}

func TestCanvasBoardsHistory(t *testing.T) {
	m, h, _, l := mobileBoards()
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	old := mobileHistory(l)
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		if !q.History || q.ID != old.room || q.Wait || q.Graph != nil || q.Version != old.version {
			return link.LiveCanvas{}, link.ErrConflict
		}
		v := link.LiveCanvas{ID: q.ID, Version: q.Version, History: old.history}
		if q.Preview == "old" {
			v.Preview = old.preview
		}
		return v, nil
	}
	srv.InviteFull()
	h.client, err = link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	b := &h.studio.browser
	read := func(preview string) {
		t.Helper()
		m.mu.Lock()
		m.queryHistory(h, l, preview)
		m.mu.Unlock()
		for range 500 {
			m.mu.Lock()
			done := b.request == nil
			m.mu.Unlock()
			if done {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("history timeout")
	}
	read("")
	if b.failed || b.preview != nil || len(b.history) != 3 {
		t.Fatal("did not fetch history separately")
	}
	read("old")
	if b.failed || b.preview == nil || b.preview.Graph.Nodes[1].Text != old.preview.Graph.Nodes[1].Text {
		t.Fatal("missing preview")
	}
	read("gone")
	if !b.failed {
		t.Fatal("revoked preview accepted")
	}
	if _, ok := b.restore(h.view.Work.Studio, l); ok {
		t.Fatal("failed read reused an old preview")
	}
}

func TestCanvasBoardsTracking(t *testing.T) {
	m, h, v, l := mobileBoards()
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	requests := make(chan link.CanvasSync, 10)
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		requests <- q
		return link.LiveCanvas{ID: q.ID, Version: "one", Presence: "others"}, nil
	}
	srv.InviteFull()
	h.client, err = link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	selected := l.editor.graph.Selected
	l.editor.plane.holding, l.editor.plane.moving = true, true
	l.markInteraction(time.Now(), false, "", 0)
	l.current.Presence = "seen"
	once := false
	tt := ui.NewTester(func(c *ui.Context) {
		if once {
			return
		}
		once = true
		m.mu.Lock()
		defer m.mu.Unlock()
		l.schedule(c, h, m)
	}, 390, 820)
	tick := func(want int, presence string) {
		t.Helper()
		once = false
		tt.Frame()
		select {
		case q := <-requests:
			if !q.Track || q.Node != want || q.ID != "room" || q.Wait || q.Graph != nil || q.Presence != presence {
				t.Fatalf("wrong tracking request %+v", q)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("position did not reach host")
		}
		for range 500 {
			m.mu.Lock()
			done := l.request == nil
			m.mu.Unlock()
			if done {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("focus refresh blocked")
	}
	tick(selected, "seen")
	if l.pending == nil || l.tracked != selected {
		t.Fatal("gesture was interrupted")
	}
	h.studio.browseBoards()
	tick(0, "others")
	h.studio.joinLive(&v.Boards[1])
	if h.studio.activeLive().trackNode(time.Now()) != 0 || h.studio.activeLive().current.Presence != "" {
		t.Fatal("focus followed the wrong room")
	}
}

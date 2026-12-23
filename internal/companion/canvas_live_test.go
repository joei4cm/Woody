package companion

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func liveDemo() link.LiveCanvas {
	var g workflow.Canvas
	g.Starter(2, "山谷清晨，阳光掠过松林。")
	g.Image = "sdxl.safetensors"
	g.Nodes[1].Text = "镜头沿着河流推进，驶向大海。"
	g.SetModel(g.Nodes[2].ID, "svd_xt_1_1.safetensors")
	g.SetModel(g.Nodes[3].ID, "svd_xt_1_1.safetensors")
	g.Selected = 0
	return link.LiveCanvas{ID: "room", Version: "one", Author: "Woody", Members: []string{"Studio iPad", "Orbit"}, Slot: &link.CanvasSlot{Version: "one", Graph: g}}
}

func nextLive(v link.LiveCanvas, version string) link.LiveCanvas {
	v.Version = version
	v.Slot = &link.CanvasSlot{Version: version, Graph: v.Slot.Graph.Clone()}
	return v
}

func TestCanvasLiveUI(t *testing.T) {
	m, h := uxStudio()
	h.client.Endpoint = ""
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{Version: "private"}
	private := &v.Canvas.Graph
	private.Add("md")
	private.Nodes[0].Text = "私有内容"
	v.Live = &link.LiveCanvas{ID: "room", Version: "one"}
	h.openCanvas()
	h.studio.canvas.editor.graph.Nodes[0].Text = "本机未保存"
	h.studio.canvas.observe(time.Now())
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
	testui.Capture(t, tt, "canvas-live-invite")
	tap("加入协作")
	l := h.studio.activeLive()
	if l == nil || l.initialized {
		t.Fatal("room must be fetched separately")
	}
	base := liveDemo()
	l.accept(liveReply{data: base})
	l.readFirst = false
	frame()
	if len(l.editor.graph.Nodes) != 5 || l.dirty || slices.Contains(tt.Texts(), "本机未保存") {
		t.Fatal("private and live drafts mixed")
	}
	testui.Capture(t, tt, "canvas-live-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "canvas-live-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("预览")
	if l.review == nil {
		t.Fatal("no live preview")
	}
	next := nextLive(base, "two")
	next.Slot.Graph.Nodes[0].Text = "海雾散去"
	l.accept(liveReply{data: next})
	if l.review != nil || !workflow.EqualContent(l.editor.graph, next.Slot.Graph) {
		t.Fatal("stale review survived")
	}
	l.editor.graph.Nodes[0].Text = "山谷里升起薄雾"
	l.editor.graph.Nodes[1].Text = "镜头转向水面"
	l.observe(time.Now())
	other := nextLive(next, "three")
	other.Author = "Studio iPad"
	other.Slot.Graph.Nodes[0].Text = "松林透出暖色晨光"
	other.Slot.Graph.Nodes[1].X += 12
	l.accept(liveReply{data: other})
	frame()
	if len(l.conflicts) == 0 {
		t.Fatal("missing conflict")
	}
	tap("查看更改")
	testui.Capture(t, tt, "canvas-live-conflict")
	tap("使用共享版本")
	if len(l.conflicts) != 0 || !l.dirty || l.editor.graph.Nodes[0].Text != other.Slot.Graph.Nodes[0].Text || l.editor.graph.Nodes[1].Text != "镜头转向水面" || l.editor.graph.Nodes[1].X != other.Slot.Graph.Nodes[1].X {
		t.Fatal("lost independent edits")
	}
	tap("退出协作")
	if h.studio.activeLive() != nil || !h.studio.canvas.dirty || h.studio.canvas.editor.graph.Nodes[0].Text != "本机未保存" {
		t.Fatal("private draft lost")
	}
	tap("加入协作")
	if !l.dirty || !l.readFirst {
		t.Fatal("rejoin must reconcile pending changes first")
	}
	h.studio.authorizeLive(&link.LiveCanvas{ID: "different"})
	if h.studio.activeLive() != nil {
		t.Fatal("previous authorization survived")
	}
}

func TestCanvasLiveMerge(t *testing.T) {
	var l canvasLive
	l.open = true
	base := liveDemo()
	l.accept(liveReply{data: base})
	g := &l.editor.graph
	g.Selected = g.Nodes[1].ID
	l.editor.plane.manual = true
	l.editor.plane.zoom = 1.6
	g.Nodes[1].Text = "local"
	l.observe(time.Now())
	other := nextLive(base, "two")
	other.Slot.Graph.Nodes[0].Text = "remote"
	l.accept(liveReply{data: other})
	if g.Nodes[0].Text != "remote" || g.Nodes[1].Text != "local" || g.Selected != g.Nodes[1].ID || !l.editor.plane.manual || l.editor.plane.zoom != 1.6 || !l.dirty || len(l.conflicts) > 0 {
		t.Fatal("lost edits, cursor or viewport")
	}
	l.stepHistory(false)
	if g.Nodes[0].Text != "remote" || g.Nodes[1].Text == "local" {
		t.Fatal("undo rolled back remote edit")
	}
	l.stepHistory(true)
	sent := g.Clone()
	g.Nodes[1].Text = "newer local"
	l.observe(time.Now())
	applied := nextLive(other, "three")
	applied.Applied = true
	applied.Slot.Graph = sent.Clone()
	l.accept(liveReply{data: applied, sent: &sent})
	if !l.dirty || g.Nodes[1].Text != "newer local" || len(l.conflicts) > 0 || l.original.Nodes[1].Text != "local" {
		t.Fatal("lost edit during upload")
	}
	l.review = l.current.Slot
	l.pause()
	if !l.readFirst || l.review != nil || !l.dirty {
		t.Fatal("pause lost edit or retained confirmation")
	}
}

func TestCanvasLiveLargeType(t *testing.T) {
	m, h := uxStudio()
	h.client.Endpoint = ""
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{}
	v.Live = &link.LiveCanvas{ID: "room"}
	h.openCanvas()
	h.studio.joinLive(v.Live)
	l := h.studio.live
	l.accept(liveReply{data: liveDemo()})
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
		for _, label := range []string{"退出协作", "关闭画布", "适应画布", "预览"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, label))
			r := b.Bounds
			if !ok || r.W < 47.99 || r.H < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
				t.Errorf("%s %s %+v", lang, label, r)
			}
		}
	}
}

// Exercise the actual authenticated endpoint and editor loop. A rejected
// conditional write must trigger rebase and resend without another tap.
func TestCanvasLiveProtocol(t *testing.T) {
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	var writes atomic.Int32
	graph := liveDemo()
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		if q.ID != graph.ID {
			return link.LiveCanvas{}, link.ErrAccess
		}
		if q.Graph == nil {
			return graph, nil
		}
		if writes.Add(1) == 1 {
			graph = nextLive(graph, "two")
			graph.Slot.Graph.Nodes[0].Text = "someone else"
			return graph, nil
		}
		if q.Version != "two" || q.Graph.Selected != 0 || q.Graph.Nodes[0].Text != "someone else" || q.Graph.Nodes[1].Text != "phone" {
			return link.LiveCanvas{}, link.ErrConflict
		}
		graph = nextLive(graph, "three")
		graph.Slot.Graph = q.Graph.Clone()
		out := graph
		out.Applied = true
		return out, nil
	}
	srv.InviteFull()
	c, err := link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	m, h := uxStudio()
	h.client = c
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{}
	v.Live = &link.LiveCanvas{ID: "room"}
	h.openCanvas()
	h.studio.joinLive(v.Live)
	l := h.studio.live
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	wait := func(version string) {
		t.Helper()
		for range 150 {
			tt.Frame()
			m.mu.Lock()
			ready := l.base == version && !l.dirty
			m.mu.Unlock()
			if ready {
				return
			}
			time.Sleep(time.Millisecond * 10)
		}
		t.Fatal("sync timeout", version, writes.Load())
	}
	wait("one")
	m.mu.Lock()
	l.editor.graph.Nodes[1].Text = "phone"
	m.mu.Unlock()
	wait("three")
	m.Suspend()
	if writes.Load() != 2 || l.editor.graph.Nodes[0].Text != "someone else" || l.editor.graph.Nodes[1].Text != "phone" || l.request != nil {
		t.Fatal("CAS recovery failed")
	}
}

func TestCanvasLiveDebounce(t *testing.T) {
	var l canvasLive
	l.open = true
	l.accept(liveReply{data: liveDemo()})
	now := time.Now()
	cancelled := false
	l.request = &liveRequest{cancel: func() { cancelled = true }}
	for i := range 10 {
		stamp := l.stamp
		l.editor.graph.Nodes[0].Text += "x"
		l.observe(now.Add(time.Duration(i) * 100 * time.Millisecond))
		l.noteEdit(stamp, now.Add(time.Duration(i)*100*time.Millisecond))
	}
	if !cancelled || l.request != nil || !l.settle.Equal(now.Add(time.Second)) {
		t.Fatal("typing blocked by pending read or indefinite debounce")
	}
	l.editor.composing = true
	if !l.touching() {
		t.Fatal("IME interrupted")
	}
	l.editor.composing = false
	l.editor.plane.holding = true
	if !l.touching() {
		t.Fatal("drag interrupted")
	}
	cancelled = false
	l.request = &liveRequest{sent: &workflow.Canvas{}, cancel: func() { cancelled = true }}
	l.pause()
	if cancelled || l.request == nil {
		t.Fatal("route change cancelled write")
	}
}

func TestCanvasLiveOffline(t *testing.T) {
	m, h := uxStudio()
	h.client.Endpoint = ""
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{}
	v.Live = &link.LiveCanvas{ID: "room"}
	h.openCanvas()
	h.studio.joinLive(v.Live)
	l := h.studio.live
	base := liveDemo()
	l.accept(liveReply{data: base})
	l.review = l.current.Slot
	l.pause()
	h.problem = link.ErrNetwork.Error()
	if !h.offlineCanvas() || l.review != nil || l.canReview() {
		t.Fatal("invalid offline review state")
	}
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	if !slices.Contains(tt.Texts(), "离线") {
		t.Fatal("missing offline state", tt.Texts())
	}
	l.editor.graph.Nodes[0].Text = "offline"
	tt.Frame()
	if !l.dirty || l.request != nil {
		t.Fatal("offline editing was blocked")
	}
	h.rechecking = true
	if h.offlineCanvas() {
		t.Fatal("exposed editor before reauthorization")
	}
	h.rechecking = false
	h.problem = link.ErrAccess.Error()
	if h.offlineCanvas() {
		t.Fatal("exposed revoked room")
	}
}

func TestCanvasLiveRecoveryRead(t *testing.T) {
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	base := liveDemo()
	remote := nextLive(base, "reconnected")
	remote.Slot.Graph.Nodes[0].Text = "desktop"
	var reads, writes atomic.Int32
	srv.CanvasSync = func(_ *link.Device, q link.CanvasSync) (link.LiveCanvas, error) {
		if q.Graph != nil {
			writes.Add(1)
			return link.LiveCanvas{}, link.ErrConflict
		}
		if reads.Add(1) == 1 {
			return link.LiveCanvas{}, link.ErrConflict
		}
		return remote, nil
	}
	srv.InviteFull()
	client, err := link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	m, h := uxStudio()
	h.client = client
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{}
	v.Live = &link.LiveCanvas{ID: "room"}
	h.openCanvas()
	h.studio.joinLive(v.Live)
	l := h.studio.activeLive()
	l.accept(liveReply{data: base})
	l.editor.graph.Nodes[1].Text = "offline"
	l.observe(time.Now())
	l.pause()
	// Drive only the room scheduler, independent of the full-host poll
	// that a transport failure schedules immediately to probe alternate routes.
	scheduled := false
	tt := ui.NewTester(func(c *ui.Context) {
		if !scheduled {
			scheduled = true
			m.mu.Lock()
			defer m.mu.Unlock()
			l.schedule(c, h, m)
		}
	}, 390, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	fetch := func() {
		t.Helper()
		scheduled = false
		tt.Frame()
		for range 500 {
			m.mu.Lock()
			ready := l.request == nil
			m.mu.Unlock()
			if ready {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("read timeout")
	}
	fetch()
	if !l.offline || !l.dirty || !l.readFirst || l.canReview() || l.next.IsZero() {
		t.Fatal("failed refresh cannot drop, publish or approve edits")
	}
	l.next = time.Time{}
	h.next = time.Now().Add(time.Hour)
	fetch()
	if l.offline || l.pending == nil || writes.Load() != 0 || reads.Load() != 2 {
		t.Fatal("failed refresh retried with stale write", reads.Load(), writes.Load())
	}
	l.accept(*l.pending)
	if !l.dirty || l.editor.graph.Nodes[0].Text != "desktop" || l.editor.graph.Nodes[1].Text != "offline" {
		t.Fatal("recovery lost changes")
	}
	m.Suspend()
}

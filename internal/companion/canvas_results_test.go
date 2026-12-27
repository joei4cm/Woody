package companion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func nodeArtifact(i int, format string, data []byte) link.Output {
	return link.Output{ID: strings.Repeat(string(rune('E'+i)), 26), Created: time.Date(2026, 6, 22, 14, 38-i*7, 0, 0, time.Local), Digest: fmt.Sprintf("%x", sha256.Sum256(data)), Format: format, Size: len(data)}
}

func resultFixture() (*Model, *host, *link.StudioView, []byte) {
	m, h := uxStudio()
	h.client.Endpoint = ""
	v := h.view.Work.Studio
	v.Canvas = liveDemo().Slot
	nodes := v.Canvas.Graph.Nodes
	v.Canvas.Graph.Selected = nodes[0].ID
	scene := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[0].Art).Fill().Fit(ui.Cover) })
	}, 900, 510)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scene.Image()); err != nil {
		panic(err)
	}
	data := buf.Bytes()
	a, b, d := nodeArtifact(0, "png", data), nodeArtifact(1, "png", data), nodeArtifact(2, "png", data)
	b.Size, d.Size = 872631, 934211
	video := nodeArtifact(3, "mp4", data)
	video.Size = 11001241
	v.Incremental = true
	v.NodeCache = map[int]link.NodeCache{
		nodes[0].ID: {Hit: true, Shared: true, Reason: "可复用", Bytes: int64(a.Size + b.Size + d.Size), Results: []link.Output{a, b, d}},
		nodes[1].ID: {Reason: "提示词已变化", Bytes: int64(b.Size + d.Size), Results: []link.Output{b, d}},
		nodes[2].ID: {Hit: true, Reason: "可复用", LastReason: "模型或权重已变化", Bytes: int64(video.Size), Results: []link.Output{video}},
	}
	h.openCanvas()
	return m, h, v, data
}

func resultServer(t *testing.T, h *host, read func(*link.Device, link.OutputRead) ([]byte, error)) *link.Host {
	t.Helper()
	var lock sync.Mutex
	srv, err := link.Listen(&lock, func() link.Snapshot { return link.Snapshot{Version: "v", State: "repo-open"} }, func(link.Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Lock(); defer lock.Unlock(); srv.Close() })
	srv.ReadOutput = read
	srv.InviteFull()
	h.client, err = link.Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func waitResult(t *testing.T, m *Model, h *host) {
	t.Helper()
	for range 500 {
		m.mu.Lock()
		done := h.studio.transfer == nil
		m.mu.Unlock()
		if done {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("result transfer timed out")
}

func TestCanvasResultsUI(t *testing.T) {
	m, h, v, data := resultFixture()
	selected := v.Canvas.Graph.Selected
	initial := v.NodeCache[selected].Results[0]
	resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) {
		if q.ID != initial.ID || q.Digest != initial.Digest || q.Offset != 0 {
			return nil, link.ErrAccess
		}
		return data, nil
	})
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(key string) {
		t.Helper()
		if err := tt.Click(key); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	testui.Capture(t, tt, "library-mobile-canvas")
	tap("节点结果")
	waitResult(t, m, h)
	frame()
	r := h.studio.results
	if r == nil || r.picture == nil || r.selected != initial || r.expired || h.hasOutput(initial) || h.studio.frame == initial.ID {
		t.Fatal("verified PNG not scoped to inspector", tt.Texts())
	}
	if !slices.Contains(tt.Texts(), "执行时会再次核验缓存。") || !slices.Contains(tt.Texts(), "跨分支复用") {
		t.Fatal("missing cache context", tt.Texts())
	}
	testui.Capture(t, tt, "library-mobile-current")
	tap("展开")
	if !r.expanded {
		t.Fatal("expand")
	}
	tt.SetSize(1180, 820)
	frame()
	tap("返回")
	if r.expanded || h.studio.results != r || r.picture == nil {
		t.Fatal("rotation or back dropped preview")
	}
	testui.Capture(t, tt, "library-mobile-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("下一步")
	if !slices.Contains(tt.Texts(), "提示词已变化") || h.studio.results.picture != nil || h.studio.transfer != nil {
		t.Fatal("prefetched stale result or missing reason", tt.Texts())
	}
	testui.Capture(t, tt, "library-mobile-miss")
	tap("下一步")
	if h.studio.transfer != nil || !slices.Contains(tt.Texts(), "上次重算 · 模型或权重已变化") {
		t.Fatal("automatically downloaded movie or omitted last reason", tt.Texts())
	}
	testui.Capture(t, tt, "library-mobile-video")
	tap("下一步")
	if !slices.Contains(tt.Texts(), "暂无结果") {
		t.Fatal("missing empty state")
	}
	tap("返回")
	if h.studio.results != nil || h.studio.canvas.editor.graph.Selected != selected || h.studio.canvas.dirty {
		t.Fatal("inspection changed draft")
	}
}

func TestCanvasResultsAccess(t *testing.T) {
	m, h, v, l := mobileCollaboration()
	id := l.editor.graph.Selected
	art := nodeArtifact(0, "png", []byte("fixture"))
	other := nodeArtifact(1, "png", []byte("private"))
	l.current.NodeCache = map[int]link.NodeCache{id: {Hit: true, Results: []link.Output{art}}}
	v.NodeCache = map[int]link.NodeCache{id: {Hit: true, Results: []link.Output{other}}}
	if l.projection(v).NodeCache[id].Results[0] != art {
		t.Fatal("wrong cache domain")
	}
	m.inspectResult(h, id)
	r := h.studio.results
	if r == nil || !r.authorized(h, art) || r.authorized(h, other) || h.hasOutput(art) {
		t.Fatal("wrong scope")
	}
	r.picture = assets.Scenes[0].Art
	h.view.Control = false
	h.recheckResults()
	if !r.expired || r.picture != nil || r.authorized(h, art) {
		t.Fatal("media survived revocation")
	}
	h.view.Control = true
	m.inspectResult(h, id)
	r = h.studio.results
	v.Live.Meta = "changed"
	h.recheckResults()
	if !r.expired || r.authorized(h, art) {
		t.Fatal("permission boundary missed")
	}
	v.Live.Meta = l.current.Meta
	m.inspectResult(h, id)
	r = h.studio.results
	l.accept(liveReply{data: link.LiveCanvas{ID: l.current.ID, Version: l.current.Version, Meta: l.current.Meta, NodeCache: map[int]link.NodeCache{id: {Reason: "产物已移除"}}}})
	h.recheckResults()
	if !r.expired || r.authorized(h, art) {
		t.Fatal("removed result still authorized")
	}
	l.current.NodeCache[id] = link.NodeCache{Hit: true, Results: []link.Output{art}}
	m.inspectResult(h, id)
	h.studio.joinLive(&v.Boards[1])
	if h.studio.results != nil || l.current.NodeCache != nil {
		t.Fatal("result followed switched board")
	}
}

func TestCanvasResultsText(t *testing.T) {
	for _, format := range []string{"md", "ics"} {
		t.Run(format, func(t *testing.T) {
			m, h := uxStudio()
			v := h.view.Work.Studio
			var graph workflow.Canvas
			id := graph.Add(format)
			graph.Node(id).Text = "Keep draft"
			v.Canvas = &link.CanvasSlot{Version: "current", Graph: graph}
			body := []byte("# Field notes\n\nA quiet morning")
			if format == "ics" {
				body = []byte("BEGIN:VCALENDAR\nEND:VCALENDAR")
			}
			item := nodeArtifact(3, format, body)
			v.NodeCache = map[int]link.NodeCache{id: {Hit: true, Results: []link.Output{item}}}
			resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) { return body, nil })
			h.openCanvas()
			old := h.studio.draft
			m.mu.Lock()
			m.inspectResult(h, id)
			m.mu.Unlock()
			waitResult(t, m, h)
			r := h.studio.results
			if r == nil || r.text != string(body) || h.studio.draft != old || !h.studio.canvas.open {
				t.Fatal("preview overwrote Studio")
			}
			m.Suspend()
			if h.studio.results != nil {
				t.Fatal("preview survived lock")
			}
		})
	}
}

func TestCanvasResultsDigest(t *testing.T) {
	m, h, v, data := resultFixture()
	data[1] ^= 1
	resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) { return data, nil })
	m.mu.Lock()
	m.inspectResult(h, v.Canvas.Graph.Selected)
	m.mu.Unlock()
	waitResult(t, m, h)
	r := h.studio.results
	if r == nil || !r.expired || r.picture != nil {
		t.Fatal("unverified image exposed")
	}
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !slices.Contains(tt.Texts(), "结果已过期，请刷新。") {
		t.Fatal("no expiry notice", tt.Texts())
	}
}

func TestCanvasResultsDelayed(t *testing.T) {
	m, h, v, data := resultFixture()
	started, release := make(chan struct{}), make(chan struct{})
	resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) {
		close(started)
		<-release
		return data, nil
	})
	defer close(release)
	m.mu.Lock()
	m.inspectResult(h, v.Canvas.Graph.Selected)
	m.mu.Unlock()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("download did not start")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	old := h.studio.results
	v.Canvas.Version = "replaced"
	h.recheckResults()
	if h.studio.transfer != nil || !old.expired || old.picture != nil {
		t.Fatal("old transfer not cancelled")
	}
	h.studio.pauseCanvas()
	if h.studio.results != nil {
		t.Fatal("result survived disconnection")
	}
}

func TestCanvasResultsLargeType(t *testing.T) {
	m, h, v, _ := resultFixture()
	tt := ui.NewTester(m.View, 320, 710)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		check := func(keys ...string) {
			tt.Frame()
			tt.Frame()
			for _, key := range keys {
				b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, key))
				r := b.Bounds
				if !ok || r.W < 47.99 || r.H < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
					t.Errorf("%s %s %+v", lang, key, r)
				}
			}
		}
		check("节点结果", "上一步", "下一步")
		m.inspectResult(h, v.Canvas.Graph.Selected)
		check("下载", "上一步", "下一步")
		h.studio.canvasBack()
	}
	v.NodeCache = nil
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "节点结果"); ok {
		t.Fatal("old host exposed unsupported inspector")
	}
}

func TestCanvasResultsStoryboard(t *testing.T) {
	m, h, v, _ := resultFixture()
	// A compact six-frame host reply. The original must never be streamed
	// to generate a thumbnail on a phone or in the background.
	scene := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Gap(3).Children(func() {
			for row := range 2 {
				ui.Row(c).Basis(0).Grow(1).Gap(3).Children(func() {
					for col := range 3 {
						idx := (row*3 + col) % len(assets.Scenes)
						ui.Box(c).Basis(0).Grow(1).Background(ui.Hex("#eff5eb")).Children(func() {
							ui.Image(c, assets.Scenes[idx].Art).Fill().Fit(ui.Cover)
						})
					}
				})
			}
		})
	}, 900, 360)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scene.Image()); err != nil {
		t.Fatal(err)
	}
	id := v.Canvas.Graph.Nodes[2].ID
	video := v.NodeCache[id].Results[0]
	var full, tasks atomic.Int32
	srv := resultServer(t, h, func(*link.Device, link.OutputRead) ([]byte, error) {
		full.Add(1)
		return nil, link.ErrAccess
	})
	srv.PreviewNode = func(_ *link.Device, q link.OutputRead) (link.NodePreview, error) {
		if q.ID != video.ID || q.Digest != video.Digest {
			return link.NodePreview{}, link.ErrAccess
		}
		return link.NodePreview{
			Current: func() bool { return true },
			Render: func(context.Context) ([]byte, error) {
				if tasks.Add(1) == 1 {
					return nil, workflow.ErrEditor
				}
				return buf.Bytes(), nil
			},
		}, nil
	}
	m.inspectResult(h, id)
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	if h.studio.transfer != nil || tasks.Load() != 0 || full.Load() != 0 {
		t.Fatal("automatic MP4 transfer")
	}
	for i := range 2 {
		if err := tt.Click("分镜预览"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
		waitResult(t, m, h)
		frame()
		r := h.studio.results
		if r == nil || r.expired || full.Load() != 0 || tasks.Load() != int32(i+1) {
			t.Fatal("expected one bounded host render per tap and no download", tt.Texts())
		}
		if i == 0 {
			if r.note != "请检查 FFmpeg 和 FFprobe" || r.picture != nil {
				t.Fatal("missing host guidance", tt.Texts())
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "下载"); !ok {
				t.Fatal("original missing")
			}
		} else if r.picture == nil || r.note != "" {
			t.Fatal("missing contact sheet")
		}
	}
	testui.Capture(t, tt, "library-mobile-storyboard")
}

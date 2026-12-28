package companion

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestShelfPhone(t *testing.T) {
	m, h, v, _ := resultFixture()
	s := &h.studio.canvas
	s.editor.inspect(v.Canvas.Graph.Nodes[0].ID)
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
	tap("组件库")
	tap("组件名称")
	tt.Type("海面晨光")
	frame()
	tap("保存子工作流")
	if len(h.shelf.Items) != 1 {
		t.Fatal(tt.Texts())
	}
	testui.Capture(t, tt, "studio-library-phone")
	count := len(s.editor.graph.Nodes)
	tap("插入子工作流 · 海面晨光")
	if len(s.editor.graph.Nodes) != count+1 || h.shelf.Open {
		t.Fatal(tt.Texts())
	}
}
func TestShelfRepaintGrant(t *testing.T) {
	m, h, v, _ := resultFixture()
	id := v.Canvas.Graph.Nodes[0].ID
	m.inspectResult(h, id)
	r := h.studio.results
	r.picture = assets.Scenes[0].Art
	r.selected = v.NodeCache[id].Results[0]
	if r.reusableFrame(h).ID != "" {
		t.Fatal("cache ticket became a reference")
	}
	ref := r.selected
	v.Items = []link.Output{ref}
	if !r.paintCopy(h, ref) {
		t.Fatal("missing reusable output")
	}
	e := h.studio.activeCanvas().editor
	if e.page != "guide" || e.graph.Selected == id || e.graph.Node(e.graph.Selected).Frame != ref.ID || e.guide.picture == nil || h.studio.results != nil {
		t.Fatal("wrong copy or preview")
	}
}
func TestShelfReelControls(t *testing.T) {
	m, h, v, _ := resultFixture()
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	nodes := v.Canvas.Graph.Nodes
	m.inspectResult(h, nodes[2].ID)
	r := h.studio.results
	r.selected = v.NodeCache[nodes[2].ID].Results[0]
	r.picture = assets.Scenes[0].Art
	r.frames = make(assets.Reel, 30)
	for i := range r.frames {
		r.frames[i] = assets.Scenes[i%2].Art
	}
	baseID := nodes[0].ID
	base, entry, ok := h.resultEntry(baseID)
	if !ok {
		t.Fatal("missing A")
	}
	baseFrames := make(assets.Reel, 30)
	for i := range baseFrames {
		baseFrames[i] = assets.Scenes[(i+1)%2].Art
	}
	r.pin = resultPin{scope: base, output: entry.Results[0], take: assets.Take{Image: baseFrames[0], Node: 1, Created: entry.Results[0].Created, Frames: baseFrames}}
	r.expanded = true
	frame()
	if err := tt.Click("播放预览"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	tt.Advance(130 * time.Millisecond)
	frame()
	if r.player.At(r.frames, nil) == r.frames[0] {
		t.Fatal("no advance", tt.Texts())
	}
	testui.Capture(t, tt, "studio-reel-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "studio-reel-tablet")
	tt.SetWindowActive(false)
	frame()
	now := r.player.At(r.frames, nil)
	tt.Advance(time.Second)
	frame()
	if now != r.player.At(r.frames, nil) {
		t.Fatal("played in background")
	}
}

func TestShelfStorageIsolation(t *testing.T) {
	m, h, v, _ := resultFixture()
	m.LoadAppearance(t.TempDir())
	m.credentials.vault = &memoryVault{}
	srv := resultServer(t, h, nil)
	srv.SaveTrusted = func([]link.TrustedDevice) error { return nil }
	pair := func() link.Client {
		srv.InviteTrusted(true)
		cli, err := link.Pair(t.Context(), srv.Address, srv.Code, "tablet")
		if err != nil {
			t.Fatal(err)
		}
		return cli
	}
	h.client = pair()
	other := &host{client: pair()}
	raw, err := v.Canvas.Graph.Fragment(v.Canvas.Graph.Selected)
	if err != nil {
		t.Fatal(err)
	}
	store := m.componentStore(h)
	if store == nil {
		t.Fatal("missing paired store")
	}
	if err := store.Save(workflow.ComponentLibrary{{Name: "Lake", Template: raw}}); err != nil {
		t.Fatal(err)
	}
	m.toggleShelf(h)
	m.toggleShelf(other)
	if len(h.shelf.Items) != 1 || h.shelf.Blocked || other.shelf.Blocked || len(other.shelf.Items) != 0 {
		t.Fatal("grant isolation")
	}
	m.forgetPhone(h)
	m.toggleShelf(h)
	if len(h.shelf.Items) != 0 || h.shelf.Blocked {
		t.Fatal("library remained after removal")
	}
}

func TestShelfMotionTransport(t *testing.T) {
	m, h, v, _ := resultFixture()
	v.MotionPreview = true
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1920, 900)), nil); err != nil {
		t.Fatal(err)
	}
	srv := resultServer(t, h, func(*link.Device, link.OutputRead) ([]byte, error) {
		t.Error("original fetched")
		return nil, link.ErrAccess
	})
	srv.PreviewNode = func(_ *link.Device, q link.OutputRead) (link.NodePreview, error) {
		if !q.Motion {
			t.Error("motion flag missing")
		}
		return link.NodePreview{Render: func(context.Context) ([]byte, error) { return buf.Bytes(), nil }, Current: func() bool { return true }}, nil
	}
	id := v.Canvas.Graph.Nodes[2].ID
	m.inspectResult(h, id)
	r := h.studio.results
	m.chooseResult(h, r, v.NodeCache[id].Results[0], true)
	waitResult(t, m, h)
	if len(r.frames) != 30 || r.note != "" || r.picture == nil {
		t.Fatal(len(r.frames), r.note)
	}
}

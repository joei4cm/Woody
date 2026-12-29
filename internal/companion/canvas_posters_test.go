package companion

import (
	"bytes"
	"context"
	"image/jpeg"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestCanvasPostersUI(t *testing.T) {
	m, h, v, data := resultFixture()
	var originals, posters atomic.Int32
	srv := resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) { originals.Add(1); return data, nil })
	tiles := map[string][]byte{}
	for i, n := range v.Canvas.Graph.Nodes {
		format := "mp4"
		if n.Tool == "shot" {
			format = "png"
		}
		out := nodeArtifact(i, format, data)
		e := link.NodeCache{Hit: true, Reason: "可复用", Results: []link.Output{out}}
		if i == 0 {
			e.Hit, e.PreviousMatch, e.Reason = false, true, "无法核验模型版本"
		}
		v.NodeCache[n.ID] = e
		scene := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(ui.Hex("#eff5eb")).Children(func() { ui.Image(c, assets.Scenes[i%len(assets.Scenes)].Art).Fill().Fit(ui.Cover) })
		}, 256, 144)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, scene.Image(), nil); err != nil {
			t.Fatal(err)
		}
		tiles[out.ID] = buf.Bytes()
	}
	srv.PreviewNode = func(_ *link.Device, q link.OutputRead) (link.NodePreview, error) {
		if !q.Poster || q.Motion || tiles[q.ID] == nil {
			return link.NodePreview{}, link.ErrAccess
		}
		return link.NodePreview{Render: func(context.Context) ([]byte, error) { posters.Add(1); return tiles[q.ID], nil }, Current: func() bool { return true }}, nil
	}
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	if posters.Load() != 0 {
		t.Fatal("legacy host asked for media")
	}
	v.NodePosters = true
	for deadline := time.Now().Add(7 * time.Second); time.Now().Before(deadline); {
		tt.Frame()
		m.mu.Lock()
		ok := true
		for id, e := range v.NodeCache {
			ok = ok && h.studio.posters.Picture(id, e.Results[0].Digest) != nil
		}
		m.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "poster-phone")
	editor := &h.studio.activeCanvas().editor
	saved := editor.graph.Selected
	toggle := func(key string) {
		t.Helper()
		if err := tt.Click(key); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	toggle("画布导航")
	tile, ok := tt.Access("点按定位，拖动平移")
	if !ok {
		t.Fatal("no map")
	}
	x, y := tile.Bounds.X+20, tile.Bounds.Y+22
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	for range 4 {
		tt.Frame()
	}
	if editor.plane.zoom < 1 || !editor.plane.manual || editor.graph.Selected != saved {
		t.Fatal("navigation changed draft or failed to zoom")
	}
	testui.Capture(t, tt, "map-phone")
	before, zoom := editor.plane.center, editor.plane.zoom
	toggle("专注画布")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "focus-phone")
	if !editor.canvasFocus || !editor.plane.mapOpen || tt.HasText("预览") {
		t.Fatal("focus not applied")
	}
	toggle("退出专注画布")
	tt.Frame()
	tt.Frame()
	if editor.canvasFocus || editor.plane.center != before || editor.plane.zoom != zoom || editor.graph.Selected != saved {
		t.Fatal("view lost")
	}
	tt.FingerDown(x, y)
	tt.FingerMove(x+60, y)
	tt.Frame()
	tt.FingerUp(x+60, y)
	tt.Frame()
	if before == editor.plane.center || editor.graph.Selected != saved {
		t.Fatal("drag lost")
	}
	toggle("画布导航")
	toggle("适应画布")

	if int(posters.Load()) != len(tiles) || originals.Load() != 0 {
		t.Fatal("unexpected requests", posters.Load(), originals.Load(), tt.Texts())
	}
	tt.SetSize(1180, 820)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "poster-tablet")
	toggle("画布导航")
	toggle("放大")
	testui.Capture(t, tt, "map-tablet")
	toggle("画布导航")
	toggle("适应画布")

	if err := tt.Click("节点结果 · 01"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	waitResult(t, m, h)
	tt.Frame()
	tt.Frame()
	if h.studio.results == nil || h.studio.results.picture == nil || originals.Load() != 1 {
		t.Fatal("poster did not open", tt.Texts())
	}
	h.studio.closeResults()
	g := &h.studio.activeCanvas().editor.graph
	n := &g.Nodes[0]
	n.X++
	if p := m.phonePosters(h, g); p.image(n.ID, false) == nil {
		t.Fatal("layout change lost poster")
	}
	item := v.NodeCache[n.ID].Results[0]
	h.view.Control = false
	h.recheckResults()
	if h.studio.posters.Picture(n.ID, item.Digest) != nil || m.phonePosters(h, g) != nil {
		t.Fatal("retained after revocation")
	}
}

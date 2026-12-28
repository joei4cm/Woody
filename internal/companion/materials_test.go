package companion

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestMaterialPhone(t *testing.T) {
	m, h, v, data := resultFixture()
	e := &h.studio.canvas.editor
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	item := nodeArtifact(3, "png", data)
	clip := nodeArtifact(4, "mp4", []byte("movie"))
	clip.Size = 6701320
	v.Materials = []link.Output{item, clip}
	v.MaterialSupport = true
	resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) {
		if q.ID != item.ID || q.Digest != item.Digest || q.Offset != 0 {
			return nil, link.ErrAccess
		}
		return data, nil
	})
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
	tap("共享素材")
	tap("PNG  ·  " + item.Created.Local().Format("01-02 15:04") + "  ·  " + item.ID[:4])
	waitResult(t, m, h)
	frame()
	h.client.Endpoint = ""
	frame()
	if h.studio.album.Picture == nil {
		t.Fatal("missing preview", tt.Texts())
	}
	testui.Capture(t, tt, "materials-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "materials-tablet")
	tap("设为参考图")
	if e.guide.item != item || e.guide.picture == nil || e.graph.Node(e.graph.Selected).Frame != item.ID || e.page != "guide" {
		t.Fatal("frame not set", tt.Texts())
	}
	v.Materials = nil
	frame()
	if e.guide.picture != nil {
		t.Fatal("reference shown after withdrawal")
	}
}

package companion

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestReferenceCardMobile(t *testing.T) {
	m, h, v, data := resultFixture()
	e := &h.studio.canvas.editor
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	o := nodeArtifact(3, "png", data)
	v.Materials = []link.Output{o}
	v.MaterialSupport, v.ReferenceSupport = true, true
	cue := workflow.Cue{Name: "雾谷", Description: "远山层叠，苍绿松林，清晨柔和的散射光"}
	v.References = []link.ReferenceCard{{ID: o.ID, Revision: strings.Repeat("B", 26), Scene: true, Card: cue}}
	resultServer(t, h, func(_ *link.Device, q link.OutputRead) ([]byte, error) {
		if q.ID != o.ID || q.Digest != o.Digest || q.Offset != 0 {
			return nil, link.ErrAccess
		}
		return data, nil
	})
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(k string) {
		t.Helper()
		if err := tt.Click(k); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	frame()
	tap("场景卡")
	tap("应用节点 02")
	tap("参考资产")
	tap("雾谷 · " + o.ID[:4])
	waitResult(t, m, h)
	frame()
	h.client.Endpoint = ""
	frame()
	testui.Capture(t, tt, "reference-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "reference-tablet")
	tap("应用参考图")
	for _, n := range e.graph.Nodes[:2] {
		if n.Sampling.Continuity.Scene != cue || n.Frame != o.ID || !n.Sampling.UsesFrame() {
			t.Fatal("not applied", tt.Texts())
		}
	}

	tap("撤销编辑")
	if e.graph.Nodes[0].Frame != "" || e.graph.Nodes[1].Frame != "" {
		t.Fatal("undo did not restore all shots")
	}
	tap("重做编辑")
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	frame()
	tap("场景卡")
	tap("参考资产")
	tap("雾谷 · " + o.ID[:4])
	tap("应用参考图")
	if e.page != "cue" {
		t.Fatal("missing replacement confirmation")
	}
	v.References = nil
	frame()
	if tt.Click("确认") == nil {
		t.Fatal("retired card still available")
	}
}

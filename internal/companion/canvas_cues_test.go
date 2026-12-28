package companion

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestContinuityMobile(t *testing.T) {
	m, h, v, _ := resultFixture()
	e := &h.studio.canvas.editor
	e.inspect(v.Canvas.Graph.Nodes[0].ID)
	e.graph.Nodes[1].Sampling.Continuity.Scene = workflow.Cue{Name: "北岸", Description: "玄武岩礁石，低雾，左侧蓝色逆光"}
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
	tap("北岸")
	tap("应用节点 02")
	testui.Capture(t, tt, "continuity-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "continuity-tablet")
	tap("应用到画布")
	if e.graph.Nodes[0].Sampling.Continuity.Scene.Name != "北岸" || e.page != "" {
		t.Fatal(e.graph, e.page)
	}
}

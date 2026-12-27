package companion

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestTakeComparisonScope(t *testing.T) {
	m, h, v, _ := resultFixture()
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	nodes := v.Canvas.Graph.Nodes
	m.inspectResult(h, nodes[0].ID)
	r := h.studio.results
	r.picture = assets.Scenes[0].Art
	frame()
	if err := tt.Click("设为对照"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	m.inspectResult(h, nodes[1].ID)
	r = h.studio.results
	if r.pin.take.Image == nil {
		t.Fatal("lost comparison")
	}
	r.selected = v.NodeCache[nodes[1].ID].Results[0]
	r.picture = assets.Scenes[1].Art
	r.expanded = true
	frame()
	testui.Capture(t, tt, "takes-phone-compare")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "takes-tablet-compare")
	delete(v.NodeCache, nodes[0].ID)
	h.recheckResults()
	if r.pin.take.Image != nil || r.picture == nil {
		t.Fatal("revoked result retained or active result lost")
	}
}

func TestTakeKeyframeReview(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Models = []string{workflow.Soul, workflow.SeedanceFrame, "svd_xt.safetensors"}
	g := workflow.Canvas{Image: workflow.Soul}
	a, b := g.Add("shot"), g.Add("shot")
	g.Node(a).Text, g.Node(b).Text = "海岸", "灯塔"
	id := g.Add("video")
	g.SetModel(id, workflow.SeedanceFrame)
	g.Node(id).Inputs = []int{a, b}
	g.Node(id).Text = "向前推进"
	if err := g.AddTake(id, v.Models[2]); err != nil {
		t.Fatal(err)
	}
	g.Selected = id
	v.Canvas = &link.CanvasSlot{Graph: g, Version: "v1"}
	s := &h.studio.canvas
	s.open = true
	s.load(v.Canvas)
	s.editor.inspect(id)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() { m.canvasPage(c, h, v) })
	}, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	check := func(name string, labels ...string) {
		tt.Frame()
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "takes-phone-"+name)
		for _, k := range labels {
			if !slices.Contains(tt.Texts(), k) {
				t.Fatalf("missing %s in %v", k, tt.Texts())
			}
		}
	}
	check("frames", "尾帧（可选）", "首尾帧将上传到 Higgsfield")
	if !workflow.EqualContent(s.editor.graph, g) {
		t.Fatal("viewing the node changed its wiring")
	}
	s.review = v.Canvas
	s.workVersion = h.view.Work.Revision
	check("review", "并行试片  ·  03 + 04", "首尾帧将上传到 Higgsfield", "确认云端生成")
}

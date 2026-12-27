package companion

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestCloudCanvasMobileReview(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Models = []string{workflow.Soul, workflow.SeedanceFrame, workflow.SeedanceText}
	var g workflow.Canvas
	g.Add("shot")
	g.Image = workflow.Soul
	g.Nodes[0].Text = "暮色中的海岸，暖光穿过薄雾。"
	id := g.Add("video")
	g.SetModel(id, workflow.SeedanceFrame)
	g.Nodes[1].Text = "沿礁石缓慢推进，保持地平线稳定。"
	g.Nodes[1].Inputs = []int{g.Nodes[0].ID}
	g.Selected = id
	v.Canvas = &link.CanvasSlot{Graph: g, Version: "v1"}
	s := &h.studio.canvas
	s.open = true
	s.load(v.Canvas)
	s.editor.inspect(id)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() { m.canvasPage(c, h, v) })
	}, 390, 810)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	snap := func(name string) { tt.Frame(); tt.Frame(); tt.Frame(); testui.Capture(t, tt, "cloud-phone-"+name) }
	snap("node")
	if !slices.Contains(tt.Texts(), "首帧将上传到 Higgsfield") {
		t.Fatal(tt.Texts())
	}
	s.review = v.Canvas
	s.workVersion = h.view.Work.Revision
	snap("review")
	if !slices.Contains(tt.Texts(), "确认云端生成") {
		t.Fatal(tt.Texts())
	}
	tt.SetSize(320, 568)
	tt.SetLocale("de")
	snap("compact")
}

package companion

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestMobileCanvasEditor(t *testing.T) {
	m, h := uxStudio()
	h.studio.draft = "沿着山谷里的河流，逐渐升向日出时的松林。"
	v := h.view.Work.Studio
	s := &h.studio.canvas
	s.open = true
	e := &s.editor
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() { e.body(c, h, v, m) })
	}, 320, 515)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	tap := func(name string) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Disabled {
			t.Fatalf("missing action %q, %v", name, tt.Texts())
		}
		x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
	}
	frame()
	tap("分镜 → 合成短片")
	if len(e.graph.Nodes) != 5 || e.graph.Nodes[0].Text != h.studio.draft {
		t.Fatal("failed to prepare draft")
	}
	e.graph.Image = v.Models[0]
	e.graph.Nodes[1].Text = "穿越松林，远方的薄雾染成金色。"
	for _, n := range e.graph.Nodes {
		if n.Tool == "video" {
			e.graph.SetModel(n.ID, v.Models[1])
		}
	}
	frame()
	testui.Capture(t, tt, "canvas-editor-mobile")
	tap("编辑")
	if !e.editing {
		t.Fatal("inspector must open without changing the active node")
	}
	tap("采样参数")
	if e.page != "sample" {
		t.Fatal("sampling controls missing")
	}
	if !e.back() || !e.editing {
		t.Fatal("should return to inspector")
	}
	frame()
	tap("下一步")
	if e.index(e.graph.Selected) != 1 {
		t.Fatal("step navigation")
	}
	tt.SetSize(920, 560)
	frame()
	testui.Capture(t, tt, "canvas-editor-tablet")
	tap("复制节点")
	if len(e.graph.Nodes) != 6 || e.index(e.graph.Selected) != 2 {
		t.Fatal("duplicate not selected", e.graph)
	}
	tap("移除步骤")
	if len(e.graph.Nodes) != 6 || !e.removing {
		t.Fatal("delete needs confirmation")
	}
	tap("移除步骤")
	if len(e.graph.Nodes) != 5 {
		t.Fatal("node not removed")
	}
	e.inspect(e.graph.Nodes[4].ID)
	frame()
	join := e.graph.Node(e.graph.Selected)
	id := join.Inputs[0]
	tap("下移")
	if join.Inputs[1] != id {
		t.Fatal("join order")
	}
	e.graph.Nodes[0].Frame = v.Items[0].ID
	tap("复制模板")
	template := tt.Clipboard()
	if template == "" || strings.Contains(template, v.Items[0].ID) {
		t.Fatal("missing export or private reference in template")
	}
	*e = canvasEditor{}
	frame()
	tap("粘贴模板")
	if len(e.graph.Nodes) != 5 || e.graph.Nodes[0].Frame != "" {
		t.Fatal("template import")
	}
	if _, _, err := e.graph.Compile(); err != nil {
		t.Fatal("edits broke compilation", err, e.graph)
	}
}

func TestCanvasBrush(t *testing.T) {
	var s workflow.Sampling
	b := canvasBrush{picture: assets.Scenes[0].Art, size: 4}
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { b.sheet(c, &s, "") }) }, 320, 200)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	draw := func() {
		tt.FingerDown(155, 68)
		tt.Frame()
		tt.FingerMove(200, 75)
		tt.Frame()
		tt.FingerMove(240, 78)
		tt.Frame()
		tt.FingerUp(240, 78)
		tt.Frame()
	}
	draw()
	if s.Mask == "" || s.Denoise <= 0 || len(b.undo) != 1 {
		t.Fatal("paint did not commit a single stroke", len(b.undo))
	}
	mask, ok := workflow.DecodeMask(s.Mask)
	if !ok || !mask.At(64, 60) {
		t.Fatal("stroke discontinuity")
	}
	b.erase = true
	draw()
	if s.Mask != "" || s.Denoise != 0 {
		t.Fatal("erase left a live mask")
	}
}

func TestCanvasTouchNavigation(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{}
	graph := &v.Canvas.Graph
	graph.Starter(2, "清晨，太阳升起，云雾逐渐消散。")
	graph.Image = v.Models[0]
	graph.Nodes[1].Text = "镜头推向远方的海岸。"
	for _, n := range graph.Nodes {
		if n.Tool == "video" {
			graph.SetModel(n.ID, v.Models[1])
		}
	}
	s := &h.studio.canvas
	s.load(v.Canvas)
	s.open = true
	tt := ui.NewTester(m.View, 360, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
	tt.SetLocale("zh-Hans")
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	testui.Capture(t, tt, "canvas-touch-phone")
	tap := func(name string) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Disabled {
			t.Fatalf("missing action %q, %v", name, tt.Texts())
		}
		x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
	}
	tap("连接模块")
	tap("04 生视频")
	if s.editor.editing || s.editor.graph.Nodes[3].Inputs[0] != graph.Nodes[0].ID {
		t.Fatal("tap wiring must stay on canvas")
	}
	tap("编辑")
	if !s.editor.editing {
		t.Fatal("editor did not open")
	}
	testui.Capture(t, tt, "canvas-touch-video")
	tap("完成")
	if s.editor.editing {
		t.Fatal("should dismiss inspector")
	}
	tap("01 分镜")
	tap("LoRA · ControlNet · 局部重绘")
	s.editor.graph.Nodes[0].Frame = v.Items[0].ID
	frame()
	box, ok := tt.Find("局部重绘")
	if !ok || box.H < 120 {
		t.Fatal("missing mask surface", box)
	}
	x := box.X + box.W/2
	tt.FingerDown(x, box.Y+30)
	tt.Frame()
	tt.FingerMove(x+5, box.Y+75)
	tt.Frame()
	tt.FingerMove(x, box.Y+105)
	tt.Frame()
	tt.FingerUp(x, box.Y+105)
	frame()
	mask, _ := workflow.DecodeMask(s.editor.graph.Nodes[0].Sampling.Mask)
	if !mask.At(66, 64) {
		t.Fatal("scroll intercepted a vertical stroke")
	}
	testui.Capture(t, tt, "canvas-touch-guide")
	tt.SetSize(1100, 780)
	frame()
	testui.Capture(t, tt, "canvas-touch-tablet")
}

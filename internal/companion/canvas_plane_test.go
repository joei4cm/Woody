package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestTouchPlane(t *testing.T) {
	var graph workflow.Canvas
	first := graph.Add("shot")
	second := graph.Add("shot")
	clip := graph.Add("video")
	graph.Node(first).Text = "日出时的松林，薄雾流动。"
	graph.Node(second).Text = "山谷尽头，海浪沿礁石散开。"
	graph.Node(clip).Model = "svd_xt_1_1.safetensors"
	var p canvasPlane
	var edits int
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			if p.view(c, &graph, 400) {
				edits++
			}
		})
	}, 740, 400)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	at := func(label string) ui.Point {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		r := b.Bounds
		if !ok || r.W < 48 || r.H < 48 {
			t.Fatalf("missing or small %s %+v", label, r)
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}
	tap := func(label string) {
		t.Helper()
		a := at(label)
		tt.FingerDown(a.X, a.Y)
		tt.FingerUp(a.X, a.Y)
		tt.Frame()
		tt.Frame()
	}
	drag := func(from, to ui.Point, cancel bool) {
		tt.FingerDown(from.X, from.Y)
		tt.FingerMove((from.X+to.X)/2, (from.Y+to.Y)/2)
		tt.Frame()
		tt.FingerMove(to.X, to.Y)
		tt.Frame()
		if cancel {
			tt.FingerCancel()
		} else {
			tt.FingerUp(to.X, to.Y)
		}
		tt.Frame()
		tt.Frame()
	}
	testui.Capture(t, tt, "plane-tablet")
	tap("连接模块 1")
	tap("接入模块 3")
	if graph.Node(clip).Inputs[0] != first || edits != 0 {
		t.Fatal("tap did not replace the upstream shot", p, graph.Node(clip))
	}
	tap("接入模块 3")
	if len(graph.Node(clip).Inputs) == 0 {
		t.Fatal("tapping input severed an edge")
	}
	tap("断开上游 1")
	if len(graph.Node(clip).Inputs) != 0 {
		t.Fatal("explicit disconnect failed")
	}
	a, b := at("连接模块 2"), at("接入模块 3")
	drag(a, b, true)
	if len(graph.Node(clip).Inputs) > 0 || p.source != 0 {
		t.Fatal("cancel committed a wire", p)
	}
	drag(a, b, false)
	if len(graph.Node(clip).Inputs) != 1 || graph.Node(clip).Inputs[0] != second {
		t.Fatal("drag did not wire the video", p, graph.Node(clip))
	}
	a = at("01 分镜")
	drag(a, ui.Point{X: a.X + 51, Y: a.Y + 17}, false)
	if graph.Node(first).X != 51 || graph.Node(first).Y != 17 || edits != 0 {
		t.Fatal("node drag", graph.Node(first), edits)
	}
	a = at("02 分镜")
	drag(a, ui.Point{X: a.X + 70, Y: a.Y + 6}, true)
	if graph.Node(second).X != 0 {
		t.Fatal("interrupted node move must not change layout", graph.Node(second).X)
	}
	tap("自动布局")
	if graph.Node(first).X != 0 {
		t.Fatal("auto layout")
	}
	tt.Pinch(370, 180, 1.4)
	tt.Frame()
	if p.zoom < 1.39 {
		t.Fatal("pinch ignored", p)
	}
	x := p.center.X
	drag(ui.Point{X: 20, Y: 15}, ui.Point{X: 92, Y: 15}, false)
	if p.center.X >= x {
		t.Fatal("pan ignored", p)
	}
	tap("适应画布")
	tt.SetSize(320, 400)
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "plane-phone")
	a = at("02 分镜")
	tt.FingerDown(a.X, a.Y)
	tt.Advance(680 * time.Millisecond)
	tt.FingerUp(a.X, a.Y)
	tt.Frame()
	if p.source != second || edits != 0 {
		t.Fatal("hold should start linking from a compact card", p, edits)
	}
	tap("取消")
	tap("01 分镜")
	if graph.Selected != first || edits != 1 {
		t.Fatal("compact edit", edits, p)
	}
	tap("连接模块")
	tap("03 生视频")
	if graph.Node(clip).Inputs[0] != first || edits != 1 {
		t.Fatal("compact link", p)
	}
}

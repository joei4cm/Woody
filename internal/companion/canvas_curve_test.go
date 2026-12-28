package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestMobileCurve(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.TrackSupport, v.KeyframeSupport, v.CurveSupport = true, true, true
	s := &h.studio.canvas
	s.open = true
	e := &s.editor
	g := &e.graph
	g.Starter(3, "清晨远景，薄雾覆盖整片松林。")
	g.Nodes[1].Text = "缓慢推进，日光穿过树隙。"
	g.Nodes[2].Text = "暮色中，河流映出晚霞。"
	g.Image = v.Models[0]
	for j := range 3 {
		g.SetModel(g.Nodes[3+j].ID, []string{"svd_xt.safetensors", "svd.safetensors", "svd_xt.safetensors"}[j])
	}
	g.Nodes[3].Trim = workflow.Trim{Head: 160, Tail: 240}
	join := &g.Nodes[6]
	e.inspect(join.ID)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(c.Theme().Surface).Children(func() { e.body(c, h, v, m) })
	}, 390, 854)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	tap := func(name string) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Disabled {
			t.Fatal(name, tt.Texts())
		}
		x, y := b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2
		tt.FingerDown(x, y)
		tt.FingerUp(x, y)
		frame()
	}

	tap("时间轴 · 05")
	tap("画中画")
	tap("关键帧")
	tap("添加中间帧")
	tap("缓动曲线")
	tap("缓入")
	tap("后段")
	tap("缓入缓出")
	s.last = g.Clone()
	pad, ok := tt.Access("拖动控制点")
	if !ok {
		t.Fatal(tt.Texts())
	}
	r := pad.Bounds
	x, y := r.X+18+(r.W-36)*.35, r.Y+18
	tt.FingerDown(x, y)
	tt.Frame()
	x, y = r.X+18+(r.W-36)*.51, r.Y+18+(r.H-36)*.18
	tt.FingerMove(x, y)
	tt.Frame()
	tt.FingerUp(x, y)
	frame()
	motion := &g.Nodes[4].Trim.Track.Motion
	s.observe(time.Now())
	if !s.dirty || motion.Tail.P2.X != 51 || motion.Tail.P2.Y != 82 || motion.Curve.P1.X != 42 {
		t.Fatal("touch drag", motion, tt.Texts())
	}
	testui.Capture(t, tt, "curve-phone")
	tap("P2")
	control, ok := tt.AccessByRole(ui.RoleSlider, "位移")
	if !ok {
		t.Fatal("missing precision slider", tt.Texts())
	}
	x, y = control.Bounds.X+control.Bounds.W*.97, control.Bounds.Y+control.Bounds.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	frame()
	if motion.Tail.P2.Y <= 90 {
		t.Fatal("precision slider", motion, control.Bounds)
	}
	tt.SetSize(1150, 940)
	frame()
	tap("时间轴 · 05")
	if _, ok := tt.Access("拖动控制点"); !ok {
		tap("画中画")
		tap("缓动曲线")
	}
	testui.Capture(t, tt, "curve-tablet")
	v.CurveSupport = false
	if id, _ := canvasAssetsIssue(*g, v); id != join.ID {
		t.Fatal("host capability", id, join.ID)
	}
}

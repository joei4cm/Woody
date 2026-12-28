package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestMobileCutTimeline(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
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
	}, 390, 690)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	testui.Capture(t, tt, "sequence-phone")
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
	s.last = g.Clone()
	slider, ok := tt.Access("保留区间")
	if !ok {
		t.Fatal("missing trim slider", tt.Texts())
	}
	x, y := slider.Bounds.X+slider.Bounds.W/4, slider.Bounds.Y+slider.Bounds.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	frame()
	s.observe(time.Now())
	if !s.dirty || len(s.undo) != 1 || g.Nodes[4].Trim.Head == 0 {
		t.Fatal("touch trim", s.dirty, g.Nodes[4].Trim)
	}
	tap("上移")
	if join.Inputs[0] != g.Nodes[4].ID {
		t.Fatal("reorder")
	}
	tt.SetSize(1000, 650)
	frame()
	testui.Capture(t, tt, "sequence-tablet")
	tap("断开连接")
	if len(join.Inputs) != 2 || join.Inputs[0] != g.Nodes[3].ID {
		t.Fatal("remove after moving")
	}

	wav := link.Output{ID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", Format: "wav", Digest: strings.Repeat("a", 64), Size: 62000, Created: time.Date(2026, 6, 22, 15, 4, 0, 0, time.Local)}
	v.TrackSupport = true
	v.Materials = []link.Output{wav}
	tt.SetSize(390, 826)
	frame()
	tap("时间轴 · 06")
	tap("画中画")
	if g.Nodes[5].Trim.Track.Width != 35 {
		t.Fatal("overlay", g.Nodes[5].Trim)
	}
	g.Nodes[5].Trim.Track.Start = 42
	frame()
	testui.Capture(t, tt, "tracks-phone")
	tap("音轨")
	tap("+  WAV")
	tap("WAV   ·   06-22 15:04   ·   ABCD")
	if g.Nodes[5].Trim.Track.Voice.ID != wav.ID {
		t.Fatal("audio", g.Nodes[5].Trim)
	}
	g.Nodes[5].Trim.Track.Voice.Start = 12
	g.Nodes[5].Trim.Track.Voice.In = 8
	g.Nodes[5].Trim.Track.Voice.Out = 16
	frame()
	testui.Capture(t, tt, "tracks-audio")
	tt.SetSize(1100, 840)
	frame()
	testui.Capture(t, tt, "tracks-tablet")

	v.KeyframeSupport = true
	tt.SetSize(390, 844)
	frame()
	tap("时间轴 · 06")
	tap("画中画")
	tap("关键帧")
	tap("添加中间帧")
	pad, ok := tt.Access("移动关键帧")
	if !ok {
		t.Fatal("missing motion pad", tt.Texts())
	}
	x, y = pad.Bounds.X+pad.Bounds.W*.76, pad.Bounds.Y+pad.Bounds.H*.22
	tt.FingerDown(x, y)
	tt.Frame()
	tt.FingerUp(x, y)
	frame()
	mtn := g.Nodes[5].Trim.Track.Motion
	if !mtn.Enabled || mtn.At != 50 || mtn.Via.X < 75 || mtn.Via.Y > 25 {
		t.Fatal(mtn, pad.Bounds)
	}
	testui.Capture(t, tt, "keyframes-phone")
	tap("精确定位")
	fine, ok := tt.AccessByRole(ui.RoleSlider, "X")
	if !ok {
		t.Fatal("missing position slider", tt.Texts())
	}
	x, y = fine.Bounds.X+fine.Bounds.W*.17, fine.Bounds.Y+fine.Bounds.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	frame()
	if x := g.Nodes[5].Trim.Track.Motion.Via.X; x >= 25 {
		t.Fatal("x control", x)
	}
	tap("精确定位")
	tt.SetSize(1100, 880)
	frame()
	tap("时间轴 · 06")
	tap("中间帧")
	testui.Capture(t, tt, "keyframes-tablet")
	tap("移除")
	if n := g.Nodes[5].Trim.Track.Motion; !n.Enabled || n.At != 0 || n.Via != (workflow.InsetPoint{}) {
		t.Fatal("remove middle", n)
	}
	tap("关闭动画")
	if n := g.Nodes[5].Trim.Track.Motion; n != (workflow.Motion{}) {
		t.Fatal("disable", n)
	}
}

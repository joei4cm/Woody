package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestCanvasSessionUX(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{Version: "base"}
	v.Canvas.Graph.Starter(2, "山谷清晨，阳光掠过松林。")
	g := &v.Canvas.Graph
	g.Image = v.Models[0]
	g.Nodes[1].Text = "镜头沿着河流推进，驶向大海。"
	g.SetModel(g.Nodes[2].ID, v.Models[1])
	g.SetModel(g.Nodes[3].ID, v.Models[1])
	v.CanvasPeers = []link.CanvasPeer{{Name: "Studio iPad", ID: "iPad"}}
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
	testui.Capture(t, tt, "canvas-start")
	tap("画布")
	s := &h.studio.canvas
	if !s.open || s.base != "base" || s.dirty {
		t.Fatal("unexpected initial state")
	}
	testui.Capture(t, tt, "canvas-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "canvas-tablet")
	tt.SetSize(390, 820)
	frame()
	tap("预览")
	if s.review == nil || h.outstanding != nil {
		t.Fatal("preview must not execute")
	}
	testui.Capture(t, tt, "canvas-review")
	h.view.Work.Revision = "changed"
	frame()
	if s.review != nil || h.outstanding != nil {
		t.Fatal("stale review")
	}
	s.editor.graph.Nodes[0].Text = "本机修改，保留镜头顺序。"
	s.observe(time.Now())
	frame()
	tap("撤销编辑")
	if s.dirty || s.editor.graph.Nodes[0].Text != g.Nodes[0].Text {
		t.Fatal("undo lost baseline")
	}
	tap("重做编辑")
	if !s.dirty {
		t.Fatal("redo lost change")
	}
	v.Canvas = &link.CanvasSlot{Version: "other", Graph: g.Clone()}
	v.Canvas.Graph.Nodes[0].Text = "桌面修改，缩短镜头。"
	frame()
	tap("查看更改")
	if s.compare == nil || !strings.HasPrefix(s.editor.graph.Nodes[0].Text, "本机") {
		t.Fatal("lost concurrent edit")
	}
	testui.Capture(t, tt, "canvas-conflict")
	tap("保留我的版本")
	if s.base != "other" || !s.dirty || h.outstanding != nil || !strings.HasPrefix(s.editor.graph.Nodes[0].Text, "本机") {
		t.Fatal("keep should only rebase local draft")
	}
	v.Canvas = &link.CanvasSlot{Version: "later", Graph: g.Clone()}
	frame()
	tap("查看更改")
	tap("使用主机版本")
	if s.base != "later" || s.dirty || !sameCanvas(*g, s.editor.graph) {
		t.Fatal("did not adopt newer version")
	}
	tap("撤销编辑")
	if !s.dirty || s.base != "later" || !strings.HasPrefix(s.editor.graph.Nodes[0].Text, "本机") {
		t.Fatal("discarded local version cannot be restored")
	}
}

func TestCanvasLargeType(t *testing.T) {
	m, h := uxStudio()
	h.view.Work.Studio.Canvas = &link.CanvasSlot{Version: "base"}
	h.view.Work.Studio.CanvasPeers = []link.CanvasPeer{{ID: "other", Name: "Studio Tablet"}}
	h.openCanvas()
	s := &h.studio.canvas
	s.editor.graph.Add("md")
	s.editor.graph.Nodes[0].Text = "ready"
	s.observe(time.Now())
	tt := ui.NewTester(m.View, 320, 710)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		for _, label := range []string{"保存到主机", "跨设备接续", "关闭画布", "检查连接", "适应画布"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(lang, label))
			r := b.Bounds
			if !ok || r.H < 47.99 || r.W < 47.99 || r.X < 0 || r.X+r.W > 321 || r.Y+r.H > 711 {
				t.Errorf("%s %s control %+v", lang, label, r)
			}
		}
	}
}

func TestCanvasHistoryBranch(t *testing.T) {
	var s canvasSession
	s.load(&link.CanvasSlot{Graph: workflow.Canvas{}})
	now := time.Now()
	g := &s.editor.graph
	g.Starter(2, "one")
	s.observe(now)
	g.Connect(g.Nodes[1].ID, g.Nodes[2].ID)
	s.observe(now.Add(time.Millisecond))
	s.stepHistory(false)
	if g.Nodes[2].Inputs[0] != g.Nodes[0].ID {
		t.Fatal("undo wiring")
	}
	g.Nodes[0].Text = "new edit"
	s.observe(now.Add(2 * time.Second))
	if len(s.redo) != 0 {
		t.Fatal("redo cannot replace new edit")
	}
}

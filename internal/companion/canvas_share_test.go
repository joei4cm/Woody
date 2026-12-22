package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestCanvasHandoffPreview(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Canvas = &link.CanvasSlot{Version: "v1"}
	g := &v.Canvas.Graph
	g.Starter(2, "晨光掠过松林，薄雾渐渐散开。")
	g.Image = v.Models[0]
	g.Nodes[1].Text = "海边山谷的第一缕阳光。"
	g.Nodes[0].Frame = v.Items[0].ID
	g.Nodes[1].Frame = v.Items[0].ID
	name := "Studio iPad · 32FE"
	v.CanvasPeers = []link.CanvasPeer{{ID: "32fe", Name: name}}
	s := &h.studio.canvas
	s.load(v.Canvas)
	s.open = true
	tt := ui.NewTester(m.View, 320, 750)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	tap := func(label string) {
		t.Helper()
		if b, ok := tt.AccessByRole(ui.RoleButton, label); ok {
			tt.ClickAt(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2)
		} else if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
	}
	tap("跨设备接续")
	tap(name)
	if h.outstanding != nil || s.peer != "32fe" || !tt.HasText("PNG × 1") || !tt.HasText("确认交接") {
		t.Fatal("expected local preview with one unique reference", tt.Texts())
	}
	testui.Capture(t, tt, "canvas-handoff-phone")
	op, ok := s.shareCommand(v, "canvas-share")
	if !ok || op.Target != "v1" || op.Peer != "32fe" || op.Canvas != nil {
		t.Fatal("wrong destination or payload", op)
	}
	v.CanvasPeers = nil
	tt.Frame()
	tt.Frame()
	if _, ok = s.shareCommand(v, "canvas-share"); ok || s.peer != "" {
		t.Fatal("missing peer remained actionable")
	}
	v.Incoming = &link.CanvasOffer{ID: "offer", From: name, Graph: g.Clone()}
	tt.Frame()
	if s.share {
		t.Fatal("new offer must cancel previous decision")
	}
	tt.Frame()
	tt.Frame()
	tap("跨设备接续")
	tap("接收画布")
	if h.outstanding != nil || !tt.HasText("覆盖存档") {
		t.Fatal("overwriting requires confirmation", tt.Texts())
	}
	if op, ok = s.shareCommand(v, "canvas-accept"); !ok || op.Target != "offer" || op.Peer != "v1" {
		t.Fatal(op)
	}
	s.dirty = true
	if _, ok = s.shareCommand(v, "canvas-accept"); ok {
		t.Fatal("overwrote local edits")
	}
	if op, ok = s.shareCommand(v, "canvas-decline"); !ok || op.Target != "offer" || op.Peer != "" {
		t.Fatal(op)
	}
	v.Incoming.ID = "new-offer"
	if _, ok = s.shareCommand(v, "canvas-decline"); ok {
		t.Fatal("stale offer")
	}
}

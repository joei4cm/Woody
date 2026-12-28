package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestDesktopCutTimeline(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	m.creative.models = []string{"studio.safetensors", "svd_xt.safetensors", "svd.safetensors"}
	d := &m.director
	for i, text := range []string{"清晨远景，薄雾覆盖整片松林。", "缓慢推进，日光穿过树隙。", "暮色中，河流映出晚霞。"} {
		d.addNode("shot", "")
		d.proposal.Steps[i].Text = text
	}
	m.setCanvasModel(m.creative.models[0])
	for i := range 3 {
		d.selectNode(i)
		d.addNode("video", "")
		d.setClipModel(i, m.creative.models[1+i%2])
	}
	d.Clips[0].Trim = workflow.Trim{Head: 160, Tail: 240}
	d.addNode("join", "")
	tt := ui.NewTester(m.View, 1340, 950)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	testui.Capture(t, tt, "sequence-desktop")
	point := func(name string) (float32, float32) {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || b.Disabled {
			t.Fatal(name, tt.Texts())
		}
		return b.Bounds.X + b.Bounds.W/2, b.Bounds.Y + b.Bounds.H/2
	}
	x, y := point("时间轴 · 04")
	xx, yy := point("时间轴 · 06")
	tt.Press(x, y)
	tt.Frame()
	tt.Move(xx, yy)
	tt.Frame()
	tt.Release(xx, yy)
	frame()
	if d.Cut[2] != 0 {
		t.Fatal("drag", d.Cut)
	}
	x, y = point("重置")
	tt.Press(x, y)
	tt.Release(x, y)
	frame()
	if d.Clips[0].Trim != (workflow.Trim{}) {
		t.Fatal("did not reset selected take")
	}
}

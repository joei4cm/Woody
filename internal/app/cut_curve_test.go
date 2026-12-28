package app

import (
	"path/filepath"

	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestDesktopCurve(t *testing.T) {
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
	tt := ui.NewTester(m.View, 1360, 1040)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()

	tap := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
	}
	tap("画中画")
	tap("关键帧")
	tap("添加中间帧")
	tap("缓动曲线")
	tap("缓入缓出")
	tap("后段")
	tap("缓出")
	tap("前段")
	pad, ok := tt.Access("拖动控制点")
	if !ok {
		t.Fatal(tt.Texts())
	}
	r := pad.Bounds
	x, y := r.X+18+(r.W-36)*.65, r.Y+r.H-18
	tt.Press(x, y)
	tt.Frame()
	x, y = r.X+18+(r.W-36)*.54, r.Y+r.H-18-(r.H-36)*.12
	tt.Move(x, y)
	tt.Frame()
	tt.Release(x, y)
	frame()
	mtn := d.Clips[0].Trim.Track.Motion
	if mtn.Curve.P1.X != 54 || mtn.Curve.P1.Y != 12 || mtn.Tail.P2.X != 58 {
		t.Fatal("curve drag", mtn, tt.Texts())
	}
	tap("P2")
	testui.Capture(t, tt, "curve-desktop")
	tap("重置曲线")
	if d.Clips[0].Trim.Track.Motion.Curve.Bezier || !d.Clips[0].Trim.Track.Motion.Tail.Bezier {
		t.Fatal("preset spilled over to second segment")
	}
}

package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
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

	wav := link.Output{ID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", Format: "wav", Digest: strings.Repeat("a", 64), Size: 62000, Created: time.Date(2026, 6, 22, 15, 4, 0, 0, time.Local)}
	d.materials = materialCollection{loaded: true, entries: []studioEntry{{Output: wav}}}
	d.Clips[0].Trim.Track = workflow.Track{Width: 35, Start: 40, Corner: 3}
	d.Clips[1].Trim.Track.Voice = workflow.Voice{ID: wav.ID, Gain: 76, Start: 12, In: 10, Out: 15}
	frame()
	testui.Capture(t, tt, "tracks-desktop")
	for _, name := range []string{"音轨", "+  WAV", "WAV   ·   06-22 15:04   ·   ABCD"} {
		x, y = point(name)
		tt.Press(x, y)
		tt.Release(x, y)
		frame()
	}
	if d.Clips[0].Trim.Track.Voice.ID != wav.ID {
		t.Fatal("audio", d.Clips[0].Trim)
	}

	tt.SetSize(1390, 1060)
	frame()
	for _, name := range []string{"画中画", "关键帧", "添加中间帧"} {
		x, y = point(name)
		tt.Press(x, y)
		tt.Release(x, y)
		frame()
	}
	pad, ok := tt.Access("移动关键帧")
	if !ok {
		t.Fatal("missing motion pad", tt.Texts())
	}
	x, y = pad.Bounds.X+pad.Bounds.W*.18, pad.Bounds.Y+pad.Bounds.H*.69
	tt.Press(x, y)
	tt.Frame()
	tt.Release(x, y)
	frame()
	motion := d.Clips[0].Trim.Track.Motion
	if !motion.Enabled || motion.At != 50 || motion.Via.X > 20 || motion.Via.Y < 65 {
		t.Fatal(motion, pad.Bounds)
	}
	testui.Capture(t, tt, "keyframes-desktop")
}

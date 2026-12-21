package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/testui"
)

func TestStudioCanvasUX(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("从晨雾中的松林飞向海岸，剪成两段短片。")
	s, d := &m.creative, &m.director
	s.mode = directorMode
	tt := ui.NewTester(m.View, 1280, 800)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	snapshot := func(name string) {
		tt.Frame()
		tt.Frame()
		testui.Capture(t, tt, "woody-canvas-"+name)
	}
	snapshot("start")
	for i, prompt := range []string{"日出时的松林，低空掠过松枝，雾气流动。", "山谷尽头，阳光洒向海面，浪花沿礁石散开。"} {
		d.addNode("shot", "")
		d.proposal.Steps[i].Text = prompt
		d.addNode("video", "")
		d.Clips[i].Model = "svd_xt.safetensors"
	}
	d.addNode("join", "")
	s.models = []string{"sd_xl_base_1.0.safetensors", "svd_xt.safetensors"}
	s.scanned = true
	s.model[0] = s.models[0]
	d.selectNode(0)
	snapshot("nodes")
	tt.SetSize(800, 620)
	snapshot("compact")
}

func TestCanvasStarterNavigation(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.openCreative("林间日出")
	m.creative.mode = directorMode
	d := &m.director
	tt := ui.NewTester(m.View, 1040, 680)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "分镜  →  MP4  →  合成短片")
	if d.nodeCount() != 5 || d.active != "" || len(d.Tasks) != 0 || len(d.Cut) != 2 || d.Clips[1].Source != 1 {
		t.Fatal("starter must only prepare a connected draft")
	}
	for _, id := range []int{1, firstClip, firstClip + 1, cutNode} {
		clickSave(t, tt, "下一步")
		if d.selected != id {
			t.Fatal("unexpected step", d.selected, id)
		}
	}
	clickSave(t, tt, "上一步")
	if d.selected != firstClip+1 || !d.manualView {
		t.Fatal("should focus previous clip")
	}
	clickSave(t, tt, "适应画布")
	if d.manualView || d.zoom > 1 {
		t.Fatal("fit should restore auto framing")
	}
}

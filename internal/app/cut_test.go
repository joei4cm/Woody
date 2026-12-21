package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCutConnect(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("pine")
	m.creative.mode = directorMode
	d := &m.director
	d.addNode("shot", "pine")
	d.addNode("shot", "")
	d.proposal.Steps[1].Text = "sea"
	d.addNode("video", "")
	d.addNode("video", "")
	d.addNode("join", "")
	m.creative.models = []string{"xl.safetensors", "svd.safetensors", "svd_xt.safetensors"}
	m.creative.model[0] = m.creative.models[0]
	d.Clips[0].Model = m.creative.models[1]
	d.Clips[1].Model = m.creative.models[2]
	tt := ui.NewTester(m.View, 1280, 850)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "连接模块 1", "接入模块 3")
	if d.Clips[0].Source != 0 {
		t.Fatal(d.Clips, d.problem)
	}
	pt := func(label string) ui.Point {
		t.Helper()
		b, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatal(label)
		}
		return ui.Point{X: b.Bounds.X + b.Bounds.W/2, Y: b.Bounds.Y + b.Bounds.H/2}
	}
	drag := func(from, to ui.Point) {
		tt.Press(from.X, from.Y)
		tt.Frame()
		tt.Move(to.X, to.Y)
		tt.Frame()
		tt.Release(to.X, to.Y)
		tt.Frame()
		tt.Frame()
	}
	drag(pt("连接模块 2"), pt("接入模块 3"))
	if d.Clips[0].Source != 1 {
		t.Fatal("drag to rewire", d.Clips, d.problem)
	}
	a := pt("01 分镜")
	drag(a, ui.Point{X: a.X + 34, Y: a.Y + 19})
	if d.offset[0].X < 30 || d.offset[0].Y < 15 {
		t.Fatal("move", d.offset[0], d.pan)
	}
	clickSave(t, tt, "自动布局")
	if d.offset[0] != (ui.Point{}) {
		t.Fatal("reset")
	}
	d.moveSource(0, 1)
	if d.Clips[0].Source != 0 {
		t.Fatal("changed link on reorder")
	}
	r, err := m.compileRoutine(time.Now())
	if err != nil || r.Steps[2].Model != d.Clips[0].Model || r.Steps[2].Inputs[0] != 0 {
		t.Fatal(r, err)
	}
	directorApproval(t, m)
	d.connect(1, firstClip)
	m.admitRoutine()
	if len(d.Tasks) != 0 {
		t.Fatal("rewired after review")
	}
	d.removeNode(1)
	if d.Clips[0].Source != -1 {
		t.Fatal("unexpected replacement")
	}
	if _, err := m.compileRoutine(time.Now()); err == nil {
		t.Fatal("missing frame")
	}
	d.removeNode(firstClip)
	if len(d.Cut) != 1 || d.Cut[0] != 0 {
		t.Fatal("dangling edge")
	}
}

func TestCutTextVideo(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("private")
	m.creative.mode = directorMode
	d := &m.director
	d.addNode("video", "")
	model := "wan2.1_t2v_1.3B_fp16.safetensors"
	m.creative.models = []string{model, "svd.safetensors"}
	d.setClipModel(0, model)
	d.Clips[0].Prompt = "clouds over a lake"
	d.setClipModel(0, "svd.safetensors")
	if d.Clips[0].Prompt != "" {
		t.Fatal("unrelated prompt")
	}
	d.setClipModel(0, model)
	if d.Clips[0].Prompt != "clouds over a lake" {
		t.Fatal("motion lost")
	}
	tt := ui.NewTester(m.View, 1380, 880)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "预览")
	if !d.reviewing || d.approved.Image != "" || len(d.approved.Steps) != 1 || d.approved.Steps[0].Text != d.Clips[0].Prompt {
		t.Fatal(d.approved)
	}
	m.creative.models = nil
	m.admitRoutine()
	if len(d.Tasks) != 0 {
		t.Fatal("stale model")
	}
}

func TestCutTemplateRoundTrip(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("forest")
	m.creative.mode = directorMode
	m.creative.models = []string{"sdxl.safetensors", "svd.safetensors"}
	m.creative.model[0] = m.creative.models[0]
	d := &m.director
	d.addNode("shot", "forest")
	d.sample[0].seed = "1000"
	d.sample[0].Negative = "blur"
	d.duplicate(0)
	d.sample[1].seed = "2000"
	d.addNode("video", "")
	d.setClipModel(0, m.creative.models[1])
	d.sample[firstClip].Motion = 96
	d.moveSource(1, 0)
	d.removeNode(1)
	if d.Clips[0].Source != 0 || d.sample[0].seed != "2000" {
		t.Fatal("disconnected settings")
	}
	d.aspect = "9:16"
	d.recipient = "previous host"
	tt := ui.NewTester(m.View, 1280, 920)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "复制模板")
	if tt.Clipboard() == "" {
		t.Fatal(d.problem)
	}
	d.resetBoard()
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "粘贴模板")
	r, err := m.compileRoutine(time.Now())
	if err != nil || r.Aspect != "9:16" || r.Steps[0].Sampling.Seed != 2000 || r.Steps[1].Sampling.Motion != 96 || d.recipient != "" {
		t.Fatal(r, err, d.problem)
	}
	clickSave(t, tt, "预览")
	d.sample[0].Steps = 42
	m.admitRoutine()
	if len(d.Tasks) != 0 || d.reviewing || d.problem == "" {
		t.Fatal("stale sampler approval")
	}
}

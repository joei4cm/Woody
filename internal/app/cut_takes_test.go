package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestTakeInspector(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	m.cloud.client = m.cloud.client.WithHiggsfield("fake-key-only")
	m.creative.models = []string{"svd_xt.safetensors"}
	d := &m.director
	d.addNode("shot", "夜色中的海岸，远处的灯塔尚未点亮。")
	d.addNode("shot", "")
	d.proposal.Steps[1].Text = "暖光亮起，远海的雾缓慢散开。"
	m.setCanvasModel(workflow.Soul)
	d.addNode("video", "")
	d.setClipModel(0, workflow.SeedanceFrame)
	d.Clips[0].Source, d.Clips[0].End = 0, 2
	d.Clips[0].Prompt = "沿礁石向灯塔推进，保持构图稳定。"
	d.sample[0].seed = "123"
	d.moveSource(0, 1)
	if d.Clips[0].Source != 1 || d.Clips[0].End != 1 {
		t.Fatal("reordered keyframes")
	}
	d.moveSource(1, 0)
	d.selectNode(firstClip)
	m.extendCanvas(func(g *workflow.Canvas) error { return g.AddTake(g.Selected, m.creative.models[0]) })
	if d.nodeCount() != 4 || d.selected != firstClip+1 || d.Clips[1].End != 0 || d.sample[0].seed != "123" {
		t.Fatal("take insertion", d.problem)
	}
	d.selectNode(firstClip)
	tt := ui.NewTester(m.View, 1340, 950)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	snap := func(name string) { tt.Frame(); tt.Frame(); testui.Capture(t, tt, "takes-desktop-"+name) }
	snap("node")
	if !slices.Contains(tt.Texts(), "首尾帧将上传到 Higgsfield") {
		t.Fatal(tt.Texts())
	}
	r, err := m.compileRoutine(time.Now())
	if err != nil || !r.TrialPair(2) || !slices.Equal(r.Steps[2].Inputs, []int{0, 1}) {
		t.Fatal(err, r)
	}
	d.approved, d.reviewing = r, true
	snap("review")
	if !slices.Contains(tt.Texts(), "并行试片  ·  03 + 04") {
		t.Fatal(tt.Texts())
	}
	d.reviewing = false
	d.removeNode(0)
	if d.Clips[0].Source != -1 || d.Clips[0].End != 0 {
		t.Fatal("promoted final frame")
	}
}

func TestTakeSecondGPUProgress(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	d := &m.director
	d.active = "active"
	d.Tasks = []workflow.Routine{{ID: d.active, Steps: []workflow.Step{
		{Idea: workflow.Idea{Tool: "video"}, Model: workflow.SeedanceFrame, Pending: &workflow.Job{ID: "left", Video: true}},
		{Idea: workflow.Idea{Tool: "video"}, Model: "svd_xt.safetensors", Pending: &workflow.Job{ID: "right", Video: true}},
	}}}
	for _, id := range []string{"right", "left", "unrelated"} {
		m.updateGPU(d.active, workflow.Progress{ID: id, Value: 5, Total: 12})
		if d.gpu.job != "right" || d.gpu.current != 5 {
			t.Fatal("lost local progress or accepted another job", id)
		}
	}
}

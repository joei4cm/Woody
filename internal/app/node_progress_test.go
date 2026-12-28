package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestNodeProgressDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	d.active = strings.Repeat("A", 26)
	d.cancel = func() {}
	d.Tasks = []workflow.Routine{{ID: d.active, Created: time.Now(), Trigger: "now", Wired: true, State: workflow.Running, Image: workflow.Soul, Steps: []workflow.Step{
		{Idea: workflow.Idea{Tool: "shot", Text: "山谷日落 · 开场分镜"}, Output: "frame.png"},
		{Idea: workflow.Idea{Tool: "video", Text: "落日隐入群山"}, Inputs: []int{0}, Model: workflow.SeedanceFrame, Pending: &workflow.Job{ID: "cloud", Video: true}},
		{Idea: workflow.Idea{Tool: "video"}, Inputs: []int{0}, Model: "svd_xt.safetensors", Pending: &workflow.Job{ID: "local", Video: true}},
	}}}
	m.updateGPU(d.active, workflow.Progress{Ordinal: 2, Stage: workflow.StageGenerate})
	m.updateGPU(d.active, workflow.Progress{Ordinal: 3, ID: "local", Value: 14, Total: 24})
	m.updateGPU(d.active, workflow.Progress{Ordinal: 2, ID: "local", Value: 5, Total: 7})
	m.updateGPU(d.active, workflow.Progress{Ordinal: 3, ID: "wrong", Value: 2, Total: 5})
	tt := ui.NewTester(m.View, 1270, 840)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if !slices.Contains(tt.Texts(), "采样  14 / 24") || !slices.Contains(tt.Texts(), "正在生成") {
		t.Fatal(tt.Texts())
	}
	testui.Capture(t, tt, "progress-desktop")
	d.Tasks[0].Steps[2].Output = "done"
	m.updateGPU(d.active, workflow.Progress{Ordinal: 3, ID: "local", Value: 24, Total: 24})
	meters := d.activeNodes(d.Tasks[0])
	if meters[1].Ordinal != 0 || meters[0].Ordinal != 2 {
		t.Fatal(meters)
	}
	d.active = ""
}

func TestNodeProgressProjection(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	m.mu.Lock()
	dev := m.sharing.host.Devices()[0]
	m.mu.Unlock()
	other := trustedPair(t, m, true)
	m.mu.Lock()
	m.loadDirector()
	d := &m.director
	d.active = strings.Repeat("A", 26)
	stopped := make(chan struct{}, 2)
	d.cancel = func() { stopped <- struct{}{} }
	d.owner = dev
	d.stopWait = strings.Repeat("D", 26)
	d.Tasks = []workflow.Routine{{ID: d.active, Created: time.Now(), Due: time.Now(), Label: "phone", Project: m.repoPath, Trigger: "device", Recipient: planRecipient(dev), State: workflow.Running, Image: "private-model.safetensors", Steps: []workflow.Step{{Idea: workflow.Idea{Tool: "shot", Text: "private-prompt"}, Pending: &workflow.Job{ID: "private-receipt"}}}}}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		d.active, d.cancel, d.owner = "", nil, nil
		d.Tasks = nil
		m.mu.Unlock()
	}()
	m.updateGPU(d.active, workflow.Progress{ID: "private-receipt", Ordinal: 1, Value: 4, Total: 7})
	v := fetchWork(t, c).Work.Studio
	b, _ := json.Marshal(v.Plans)
	if len(v.Plans) != 1 || v.Plans[0].Nodes[0].Value != 4 || strings.Contains(string(b), "private-") {
		t.Fatal(string(b))
	}
	if v := fetchWork(t, other).Work.Studio; len(v.Plans) != 0 {
		t.Fatal("other device saw progress")
	}
	stop := link.Operation{Mode: "stop-wait", Target: v.Plans[0].WaitToken}
	if other.Send(t.Context(), studioCommand(t, other, stop)) == nil || len(stopped) != 0 {
		t.Fatal("other grant stopped plan")
	}
	if err := c.Send(t.Context(), studioCommand(t, c, stop)); err != nil || len(stopped) != 1 {
		t.Fatal("owner cannot stop", err)
	}
	if c.Send(t.Context(), studioCommand(t, c, stop)) == nil {
		t.Fatal("replayed stop")
	}
	m.mu.Lock()
	d.Tasks[0].State = workflow.Paused
	d.active = "hold"
	m.mu.Unlock()
	plan := fetchWork(t, c).Work.Studio.Plans[0]
	resume := link.Operation{Mode: "resume-wait", Target: plan.ID, OriginVersion: plan.ResumeToken}
	if plan.Repair.Incident.ID != "" || plan.ResumeToken == "" || other.Send(t.Context(), studioCommand(t, other, resume)) == nil {
		t.Fatal("resume grant")
	}
	if err := c.Send(t.Context(), studioCommand(t, c, resume)); err != nil {
		t.Fatal(err)
	}
	if c.Send(t.Context(), studioCommand(t, c, resume)) == nil {
		t.Fatal("replayed resume")
	}
}

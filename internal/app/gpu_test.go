package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/workflow"
)

func TestGPUHoldAndPriority(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	m.openCreative("")
	m.creative.models = []string{"xl.safetensors"}
	m.creative.model[0] = m.creative.models[0]
	m.holdGPU()
	for _, caption := range []string{"first", "second"} {
		m.director.addNode("shot", caption)
		directorApproval(t, m)
		m.admitRoutine()
	}
	d := &m.director
	if len(d.Tasks) != 2 || d.active != "" || !d.GPUHold {
		t.Fatal("unexpected dispatch", d.problem)
	}
	id := d.Tasks[0].ID
	m.changeRoutine(id, "promote")
	if waiting := d.queuedGPU(); len(waiting) != 2 || waiting[0].ID != id {
		t.Fatal("wrong presentation order")
	}
	m.CloseSharing()
	second := NewModel(path)
	t.Cleanup(second.CloseSharing)
	second.loadDirector()
	q := &second.director
	if !q.GPUHold || q.active != "" || q.NextGPU != id || len(q.Tasks) != 2 {
		t.Fatal("queue lost")
	}
	second.changeRoutine(id, "pause")
	if q.NextGPU != "" || q.Tasks[0].State != workflow.Paused {
		t.Fatal("priority not revoked")
	}
	q.Tasks[1].Due = time.Now().Add(time.Hour)
	second.changeRoutine(q.Tasks[1].ID, "promote")
	if q.NextGPU != "" {
		t.Fatal("future task promoted")
	}
}

func TestGuideMaskEdit(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	d.addNode("shot", "coast")
	f := &d.sample[0]
	pic, _ := new(windowStub).Capture(t.Context())
	f.refPreview, _ = ui.DecodeBitmap(pic.JPEG)
	f.reference = workflow.Reference{Name: "Woody-20261012-100000-ABCDEFGHIJKL.png", Digest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	m.creative.files = []string{f.reference.Name}
	m.creative.models = []string{"xl.safetensors"}
	m.creative.model[0] = m.creative.models[0]
	tt := ui.NewTester(m.View, 1280, 920)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "LoRA · ControlNet · 局部重绘")
	tt.Frame()
	tt.Press(300, 455)
	tt.Frame()
	tt.Move(355, 455)
	tt.Frame()
	tt.Release(355, 455)
	tt.Frame()
	if f.Mask == "" || f.Denoise == 0 {
		t.Fatal("no stroke")
	}
	r, err := m.compileRoutine(time.Now())
	if err != nil || r.Steps[0].Reference != f.reference {
		t.Fatal("no attachment", err)
	}
	clickSave(t, tt, "撤销笔画")
	if f.Mask != "" || f.Denoise != 0 {
		t.Fatal("stroke still present", len(f.undo))
	}
	f.Control, f.ControlWeight = "missing.safetensors", .8
	if _, err = m.compileRoutine(time.Now()); err == nil {
		t.Fatal("untrusted adapter")
	}
}

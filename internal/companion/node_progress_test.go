package companion

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestNodeProgressMobile(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Incremental = true
	h.studio.files = true
	r := &v.Plans[0]
	r.State = workflow.Running
	r.WaitToken = r.ID
	r.Nodes = [2]link.NodeProgress{
		{Ordinal: 3, Tool: "video", Provider: "Higgsfield", Stage: workflow.StageGenerate},
		{Ordinal: 4, Tool: "video", Provider: "ComfyUI", Stage: workflow.StageSample, Value: 14, Total: 24},
	}
	if refreshInterval(h, h, h.view) != time.Second {
		t.Fatal("foreground run stays idle")
	}
	tt := ui.NewTester(m.View, 390, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	if !slices.Contains(tt.Texts(), "采样  14 / 24") || !slices.Contains(tt.Texts(), "正在生成") {
		t.Fatal(tt.Texts())
	}
	testui.Capture(t, tt, "progress-phone")
	tt.SetSize(1180, 820)
	frame()
	testui.Capture(t, tt, "progress-tablet")
	tt.SetSize(330, 720)
	tt.SetLocale("de")
	frame()
	r.Nodes[1].Provider = "private-model"
	frame()
	if slices.Contains(tt.Texts(), "private-model") {
		t.Fatal("untrusted provider")
	}
	r.State = workflow.Paused
	tt.SetLocale("zh-Hans")
	frame()
	if slices.Contains(tt.Texts(), "正在生成") {
		t.Fatal("stale progress")
	}
}

package companion

import (
	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestRepairPhone(t *testing.T) {
	m, h := uxStudio()
	v := h.view.Work.Studio
	v.Incremental = true
	v.PlannerName, v.Planner = "Mika", "writer"
	h.studio.files = true
	r := &v.Plans[0]
	r.State = workflow.Uncertain
	r.Repair.Incident = workflow.Incident{ID: rand.Text(), Findings: [2]workflow.Finding{{Node: 3, Code: workflow.FaultQuota, Provider: "Higgsfield", Receipt: true}, {Node: 4, Code: workflow.FaultMemory, Provider: "ComfyUI"}}}
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	testui.Capture(t, tt, "repair-phone")
	frame()
	if err := tt.Click("继续执行"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	text := strings.Join(tt.Texts(), " ")
	if !strings.Contains(text, "确认") || !strings.Contains(text, "重复执行") {
		t.Fatal(text)
	}
	r.Repair.Incident.ID = rand.Text()
	frame()
	if h.studio.launch.ID != "" {
		t.Fatal("stale confirmation")
	}
	tablet := ui.NewTester(m.View, 1024, 768)
	tablet.SetLocale("zh-Hans")
	tablet.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tablet.Frame()
	tablet.Frame()
	tablet.Frame()
	testui.Capture(t, tablet, "repair-tablet")
}

func TestRemedyTouch(t *testing.T) {
	for _, size := range [][2]int{{390, 844}, {1024, 768}} {
		m, h := uxStudio()
		h.studio.files = true
		v := h.view.Work.Studio
		v.Incremental = true
		r := &v.Plans[0]
		r.State = workflow.Uncertain
		r.Repair.Incident = workflow.Incident{ID: rand.Text(), Findings: [2]workflow.Finding{{Node: 3, Code: workflow.FaultMemory, Provider: "ComfyUI"}}}
		r.Repair.Remedy = workflow.Remedy{Kind: workflow.ReduceFrame, Width: 1024, Height: 576, Node: 3}
		tt := ui.NewTester(m.View, size[0], size[1])
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
		frame()
		if err := tt.Click("修复方案"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		frame()
		if !strings.Contains(strings.Join(tt.Texts(), " "), "512 × 288") || strings.Contains(strings.Join(tt.Texts(), " "), "继续执行") {
			t.Fatal(tt.Texts())
		}
		if size[0] == 390 {
			testui.Capture(t, tt, "remedy-phone")
		} else {
			testui.Capture(t, tt, "remedy-tablet")
		}
		if err := tt.Click("取消"); err != nil {
			t.Fatal(err)
		}
		frame()
		if strings.Contains(strings.Join(tt.Texts(), " "), "确认修复并执行") {
			t.Fatal("still open")
		}
	}
}

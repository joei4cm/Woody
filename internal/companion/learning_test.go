package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/learning"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestLearningMobile(t *testing.T) {
	m, h, _ := pairedTask()
	h.view.State = "reviewing"
	h.view.CanConfirm = false
	h.view.Work.Review = &link.Review{Round: 1}
	h.view.Work.Learning = &learning.View{
		Token: "local", Used: 2, Skills: learning.Skills(), Suggested: "recovery",
		Readers: []learning.Reader{{ID: "provider:qa", Name: "localhost · qwen3-coder · Kai"}},
	}
	tt := ui.NewTester(m.View, 390, 844)
	tt.SetLocale("zh-Hans")
	tt.SetInsets(24, 0, 18, 0)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame := func() {
		for range 3 {
			tt.Frame()
		}
	}
	frame()
	if err := tt.Click("项目经验"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	if h.tab != settings || h.panel != "learning" {
		t.Fatal("review entry did not open panel")
	}
	testui.Capture(t, tt, "bullseye-learning")
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	if h.tab != task {
		t.Fatal("review position lost")
	}
	h.goTo(settings)
	frame()
	if err := tt.Click("项目经验"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	frame()
	tt = ui.NewTester(m.View, 1024, 768)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	frame()
	testui.Capture(t, tt, "tablet-learning")
	if trackedWrite(link.Command{Op: &link.Operation{Kind: "learning"}}) != "learning" {
		t.Fatal("missing write receipt")
	}
}

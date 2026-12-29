package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
)

func TestCraftAssignment(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "定义重试边界\n恢复断点\n核对交付摘要\n检查弱网回归"
	tt := ui.NewTester(m.View, 1180, 780)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	clickSave(t, tt, "自动接力", "手动分工", "协作画布")
	f := &m.flow
	if len(f.nodes) != 4 {
		t.Fatal(len(f.nodes))
	}
	m.goal = "弱网下可靠接续创作任务"
	f.nodes[0].kind = planning
	f.nodes[1].Scope = "internal/link/resume.go"
	f.nodes[2].Scope = "internal/store/digest.go"
	f.nodes[1].After = []int{0}
	f.nodes[2].After = []int{0}
	f.nodes[3].kind = inspection
	f.nodes[3].After = []int{1, 2}
	f.selected = 1
	f.arrange()
	for range 4 {
		tt.Frame()
	}
	testui.Capture(t, tt, "flow-desktop")
	clickSave(t, tt, "执行顺序 · 04")
	if f.selected != 3 || f.linking != 0 || len(f.nodes[3].After) != 2 || !f.editing {
		t.Fatal("jump changed the plan")
	}

}

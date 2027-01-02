package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/conductor"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/testui"
)

func TestConductorTouch(t *testing.T) {
	for _, width := range []int{390, 1080} {
		m, h, _ := pairedTask()
		h.tab = collab
		w := h.view.Work
		w.Groups = []link.Group{{ID: "studio", Name: "交付工作组", Members: []string{"kai", "mia"}}}
		w.Group = "studio"
		w.Ready = true
		w.Members = []link.Member{{ID: "kai", Name: "Kai", Writer: true, Reader: true}, {ID: "mia", Name: "Mia", Writer: true, Reader: true}}
		w.Crew = []conductor.Agent{{ID: "kai", Name: "Kai", Writer: true, Reader: true}, {ID: "mia", Name: "Mia", Writer: true, Reader: true}}
		w.Crew[0].Kept[conductor.Code] = 3
		w.Crew[1].Matches[conductor.Interface] = true
		h.goal = "@api/status.go 实现任务状态查询\n@ui/status.go 设计状态视图 → @api/status_test.go 覆盖断网重试"
		tt := ui.NewTester(m.View, width, 844)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
		tt.Frame()
		click := func(s string) {
			t.Helper()
			if err := tt.Click(s); err != nil {
				t.Fatal(width, err)
			}
			tt.Frame()
			tt.Frame()
		}
		click("智能分工")
		name := "proposal-phone"
		if width > 400 {
			name = "proposal-tablet"
		}
		testui.Capture(t, tt, name)
		if !tt.HasText("同类验收 3 次") {
			t.Fatal("no memory")
		}
		click("项目记忆")
		if tt.HasText("同类验收 3 次") {
			t.Fatal("could not disable memory")
		}
		click("在画布中编辑")
		if len(h.parts) != 4 || h.parts[3].Kind != "复核" || len(h.parts[2].After) != 2 || h.outstanding != nil {
			t.Fatal(width, h.parts, h.outstanding)
		}
	}
}

func TestConductorNarrowLanguages(t *testing.T) {
	m, h, _ := pairedTask()
	h.tab = collab
	w := h.view.Work
	w.Groups = []link.Group{{ID: "g", Name: "Studio", Members: []string{"a"}}}
	w.Group = "g"
	w.Ready = true
	w.Crew = []conductor.Agent{{ID: "a", Name: "A", Reader: true, Writer: true}}
	h.proposal.Open = true
	h.goal = "@main.go Build → @main_test.go Test"
	tt := ui.NewTester(m.View, 320, 740)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, TextScale: 1.3})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		for range 3 {
			tt.Frame()
		}
		if tag == "de" || tag == "ar" || tag == "zh-Hans" {
			testui.Capture(t, tt, "narrow-plan-"+tag)
		}
		for _, label := range []string{"项目记忆", "串行执行", "只读复核", "在画布中编辑", "返回"} {
			item, ok := tt.Access(locale.Text(tag, label))
			b := item.Bounds
			if !ok || b.X < 0 || b.X+b.W > 321 || b.H < 44 || b.W < 44 || b.Y+b.H > 741 || item.Offscreen {
				t.Errorf("%s %s %+v", tag, label, b)
			}
		}
	}
}

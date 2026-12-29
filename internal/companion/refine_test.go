package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
	"woody/internal/testui"
)

func TestRefineHome(t *testing.T) {
	for _, device := range []struct {
		name  string
		width int
	}{{"phone", 390}, {"tablet", 1060}, {"mini", 320}} {
		m, _, h := pairedTask()
		m.selected = h
		h.tab = chat
		tt := ui.NewTester(m.View, device.width, 812)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		tt.SetLocale("zh-Hans")
		snap := func(label string) { tt.Frame(); tt.Frame(); testui.Capture(t, tt, label+"-"+device.name) }
		snap("home")
		h.formFor().text = "帮我汇总最近的更新，列出还需要确认的事项。"
		snap("draft")
		f := h.formFor()
		if err := tt.Click("整理会议笔记"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if f.text != "帮我汇总最近的更新，列出还需要确认的事项。\n整理会议笔记\n" || h.busy || h.pending != nil {
			t.Fatal("starter sent or replaced the draft", f.text)
		}
		const note = "帮我整理这周的工作记录。\n\n1. 按项目汇总已完成的事项。\n2. 标出还需要同事确认的部分。\n3. 给出下周的优先顺序。\n\n整理为一份简短的周报，保留原始材料链接。"
		f.text = note
		tt.Frame()
		tt.Frame()
		if err := tt.Click("展开草稿"); err != nil {
			t.Fatal(err)
		}
		snap("expanded")
		if !f.room.Expanded {
			t.Fatal("not expanded")
		}
		tt.SetSize(device.width, 430)
		tt.Frame()
		tt.Frame()
		b, ok := tt.Access("发送")
		if !ok || b.Bounds.Y+b.Bounds.H > 431 || b.Bounds.X+b.Bounds.W > float32(device.width)+1 {
			t.Fatal("lost send with keyboard", b.Bounds)
		}
		tt.SetSize(device.width, 812)
		tt.Frame()
		tt.Frame()
		if err := tt.Click("收起草稿"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if f.text != note || f.room.Expanded || h.pending != nil {
			t.Fatal("draft lost")
		}
		m = New()
		tt = ui.NewTester(m.View, device.width, 812)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		snap("pair")
	}
}

func TestRefineFocus(t *testing.T) {
	for _, width := range []int{320, 390, 1060} {
		m, h, _, _ := resultFixture()
		tt := ui.NewTester(m.View, width, 812)
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		tt.SetLocale("zh-Hans")
		frame := func() {
			for range 5 {
				tt.Frame()
			}
		}
		frame()
		s := h.studio.activeCanvas()
		selected := s.editor.graph.Selected
		b, ok := tt.Access("专注画布")
		if !ok || b.Bounds.W < 48 || b.Bounds.X+b.Bounds.W > float32(width) {
			t.Fatalf("focus button at %d: %v", width, b)
		}
		if err := tt.Click("专注画布"); err != nil {
			t.Fatal(err)
		}
		frame()
		if !s.editor.canvasFocus || s.dirty || h.pending != nil {
			t.Fatal("not local")
		}
		if width == 1060 {
			testui.Capture(t, tt, "focus-tablet")
		}
		h.studio.canvasBack()
		frame()
		if !h.studio.canvas.open || s.editor.canvasFocus || s.editor.graph.Selected != selected || s.dirty {
			t.Fatal("lost workspace")
		}
	}
}

func TestRefineStudioLaunch(t *testing.T) {
	m, h := uxStudio()
	h.tab, h.panel = chat, ""
	h.view.Work.Studio.Canvas = liveDemo().Slot
	h.studio.draft = "原有创作草稿"
	f := h.formFor()
	f.text = "保留日程安排"
	tt := ui.NewTester(m.View, 390, 812)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("工作流"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if h.panel != "studio" || h.studio.draft != "原有创作草稿" || h.studio.incoming != f.text || len(h.view.Work.Messages) > 0 || h.pending != nil {
		t.Fatal("expected staged draft")
	}
	h.panel = ""
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("创作画布"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !h.studio.canvas.open || h.studio.canvas.dirty || h.pending != nil || f.text != "保留日程安排" {
		t.Fatal("opening canvas changed draft")
	}
}

func TestRefineLocales(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	h.tab = chat
	tt := ui.NewTester(m.View, 320, 736)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true, HighContrast: true, TextScale: 1.2})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		h.formFor().text = "1\n2\n3\n4"
		for range 3 {
			tt.Frame()
		}
		for _, key := range []string{"整理会议笔记", "展开草稿", "发送"} {
			b, ok := tt.Access(locale.Text(tag, key))
			if !ok || b.Bounds.W < 48 || b.Bounds.H < 48 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 321 || b.Bounds.Y+b.Bounds.H > 737 {
				t.Errorf("%s %s %v", tag, key, b.Bounds)
			}
		}
	}
}

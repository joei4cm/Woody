package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
)

func TestCraftAssignment(t *testing.T) {
	for _, size := range [][2]int{{390, 844}, {1120, 800}} {
		m, h, _ := pairedTask()
		h.tab = collab
		w := h.view.Work
		w.Groups = []link.Group{{ID: "studio", Name: "交付工作组", Members: []string{"kai", "mia"}}}
		w.Group = "studio"
		w.Members = []link.Member{{ID: "kai", Name: "Kai", Source: "Codex", Reader: true, Writer: true}, {ID: "mia", Name: "Mia", Source: "Claude", Reader: true, Writer: true}}
		h.goal = "弱网下可靠接续创作任务"
		h.parts = []link.Part{{Kind: "规划", Member: "mia", Goal: "定义重试边界"}, {Kind: "实现", Member: "kai", Goal: "恢复断点", Scope: "internal/link/resume.go", After: []int{0}}, {Kind: "实现", Member: "mia", Goal: "核对交付摘要", Scope: "internal/store/digest.go", After: []int{0}}, {Kind: "复核", Member: "mia", Goal: "检查弱网回归", After: []int{1, 2}}}
		h.node = 1
		tt := ui.NewTester(m.View, size[0], size[1])
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse})
		for range 4 {
			tt.Frame()
		}
		name := "flow-tablet"
		if size[0] == 390 {
			name = "flow-phone"
		}
		testui.Capture(t, tt, name)
		if b, ok := tt.Access("模块 4"); !ok || b.Offscreen || b.Bounds.X+b.Bounds.W > float32(size[0]) {
			t.Fatal("review card cropped", b)
		}
		if err := tt.Click("执行顺序 · 04"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if h.node != 3 || h.moduleCollapsed || len(h.parts[3].After) != 2 || h.pending != nil || h.busy {
			t.Fatal("jump changed plan or started run")
		}

	}
}

func TestCraftReading(t *testing.T) {
	for _, width := range []int{390, 1024} {
		m, _, h := pairedTask()
		m.selected = h
		h.tab = chat
		w := h.view.Work
		w.Messages = []link.Message{
			{Mine: true, Text: "整理沿海拍摄的素材", Anchor: "a"},
			{Name: "Mia", Text: "已经按镜头顺序整理了四张参考图。", Media: "sample", Anchor: "b"},
			{Mine: true, Text: "如何验证断点恢复？", Anchor: "c"},
			{Name: "Kai", Text: "每轮先验证本地临时文件，然后在断网恢复后重新核对交付摘要。\n~~~sh\ngo test ./internal/link\n~~~", Anchor: "d"},
			{Mine: true, Text: "整理验收清单", Anchor: "e"},
			{Name: "Kai", Text: "确认交付摘要、任务状态和时间轴都已恢复。", Anchor: "f"},
			{Mine: true, Text: "把试片留给 Mia 复核", Anchor: "g"},
			{Name: "Mia", Text: "这里是两版预览，选中的版本是 B。", Media: "take", Anchor: "h"},
		}
		f := h.formFor()
		f.text = "继续检查字幕"
		tt := ui.NewTester(m.View, width, 824)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
		frame := func() {
			for range 3 {
				tt.Frame()
			}
		}
		frame()
		tap := func(label string) {
			t.Helper()
			if err := tt.Click(label); err != nil {
				t.Fatal(err, tt.Texts())
			}
			frame()
		}
		if _, ok := tt.Access("对话速览"); !ok {
			tap("对话选项")
		}
		tap("对话速览")
		target := "chapters-phone"
		if width > 390 {
			target = "chapters-tablet"
		}
		testui.Capture(t, tt, target)
		tap("代码片段")
		if _, ok := tt.Access("04 · 把试片留给 Mia 复核"); ok {
			t.Fatal("unexpected non-code row")
		}
		tap("02 · 如何验证断点恢复？")
		if f.text != "继续检查字幕" || f.outline.Open || h.chatPoint.Jump != 0 {
			t.Fatal("lost composer")
		}
	}
}

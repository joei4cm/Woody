package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"woody/internal/testui"
)

func TestNotebookPromptKeyboard(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	n.turns = []exchange{{question: "想做一条山与海的短片，怎么安排前两个镜头？", answer: "先用松林的晨光建立氛围，再用海面拉远打开空间。\n\n**第一镜 · 林间**　贴着松针上的露珠缓慢向前，清晨的逆光落在画面右侧。\n\n**第二镜 · 海上**　用水面的反光承接露珠的亮点。镜头先保持低位，再抬升露出远处的海岸线。", name: "Woody"}}
	tt := ui.NewTester(m.View, 1170, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	if err := tt.Click("会话草稿"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	testui.Capture(t, tt, "woody-tab")
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Frame()
	if n.draft != "按镜头列出画面、运镜和时长。" || n.cancel != nil || len(n.turns) != 1 || !tt.Focused("会话草稿") {
		t.Fatal("Tab must only fill the focused draft", n.draft, tt.Texts())
	}
	testui.Capture(t, tt, "woody-draft")
	prev := n.draft
	tt.Type("!")
	tt.Frame()
	tt.Frame()
	if n.draft != prev+"!" {
		t.Fatal("lost composer focus or caret", n.draft)
	}

}

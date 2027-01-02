package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/testui"
)

func TestHomeSceneControls(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	tt := ui.NewTester(m.View, 1152, 760)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, s := range landscapes {
		m.appearance.Scene = s.ID
		for _, dark := range []bool{false, true} {
			m.SetDark(dark)
			tt.Frame()
			tt.Frame()
			name := s.ID
			if dark {
				name += "-dark"
			}
			testui.Capture(t, tt, "landing-"+name)
			for _, label := range []string{"发送问题", "选择仓库目录…", "本机会话", "设备连接", "创作画布", "整理会议笔记"} {
				b, ok := tt.Access(label)
				if !ok || b.Offscreen || b.Bounds.Y+b.Bounds.H > 760 {
					t.Errorf("%s: %s unreachable", name, label)
				}
			}
		}
	}
}

func TestRefineHome(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	tt := ui.NewTester(m.View, 1320, 856)
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.SetLocale("zh-Hans")
	snap := func(label string) { tt.Frame(); tt.Frame(); testui.Capture(t, tt, label+"-desktop") }
	snap("home")
	m.SetFixture(true)
	snap("ready")
	m.research.current.draft = "帮我汇总最近的更新，列出还需要确认的事项。"
	m.research.current.focus = true
	snap("draft")
	m.page = pageResearch
	snap("chats")
	n := m.research.current
	const note = "帮我整理这周的工作记录。\n\n1. 按项目汇总已完成的事项。\n2. 标出还需要同事确认的部分。\n3. 给出下周的优先顺序。\n\n整理为一份简短的周报，保留原始材料链接。"
	n.draft = note
	tt.Frame()
	base, ok := tt.Find("会话草稿")
	if !ok {
		t.Fatal("missing editor")
	}
	clickSave(t, tt, "展开草稿")
	tt.Frame()
	large, ok := tt.Find("会话草稿")
	if !ok || large.H <= base.H || !n.room.Expanded {
		t.Fatalf("composer height %v to %v", base, large)
	}
	snap("expanded")
	clickSave(t, tt, "收起草稿")
	if n.room.Expanded || n.draft != note || len(n.turns) != 0 {
		t.Fatal("changed draft")
	}
}

func TestRefineCreativeReturn(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	tt := ui.NewTester(m.View, 1140, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	n := m.research.current
	n.draft = "山谷第一缕阳光"
	clickSave(t, tt, "创作画布")
	if !m.creative.open || m.creative.mode != directorMode || m.creative.text != n.draft {
		t.Fatal("draft not staged")
	}
	clickSave(t, tt, "分镜  →  MP4  →  合成短片", "专注画布")
	if !m.creative.canvasFocus || len(m.director.Tasks) != 0 {
		t.Fatal("unexpected dispatch")
	}
	clickSave(t, tt, "返回")
	if !m.creative.open || m.creative.canvasFocus {
		t.Fatal("back must restore editor")
	}
	clickSave(t, tt, "返回")
	if m.creative.open || n.draft != "山谷第一缕阳光" || len(n.turns) > 0 {
		t.Fatal("changed notebook")
	}
}

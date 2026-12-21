package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/testui"
)

func TestPersonalStart(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	tt := ui.NewTester(m.View, 1100, 720)
	tt.Frame()
	n := m.research.current
	if n == nil || m.repoPath != "" {
		t.Fatal("missing notebook")
	}
	n.draft = "原有笔记"
	clickSave(t, tt, "整理会议笔记")
	if !strings.HasPrefix(n.draft, "原有笔记\n整理会议笔记") || len(n.turns) != 0 || m.draft != "" {
		t.Fatal("suggestion changed project, sent or replaced draft", n.draft)
	}
	clickSave(t, tt, "发送问题")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return n.cancel == nil })
	if m.page != pageResearch || m.research.current != n || len(n.turns) != 1 || m.sessionState() != core.StateIdle {
		t.Fatal("unexpected scope after send")
	}
	tt.Frame()
	clickSave(t, tt, "引用")
	if !strings.Contains(n.draft, n.turns[0].answer) || m.draft != "" {
		t.Fatal("quote crossed scopes")
	}
}

func TestPersonalScroll(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	for range 15 {
		n.turns = append(n.turns, exchange{name: "Woody", question: "Where?", answer: "Here."})
	}
	tt := ui.NewTester(m.View, 1180, 720)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if n.scroll.MaxY < 200 {
		t.Fatal("invalid fixture", n.scroll)
	}
	n.scroll.Y = 55
	n.follow = true
	tt.Frame()
	if n.scroll.Y > 80 {
		t.Fatal("reply stole scroll", n.scroll)
	}
	clickSave(t, tt, "回到最新")
	tt.Frame()
	if n.scroll.MaxY-n.scroll.Y > 48 {
		t.Fatal("failed to jump", n.scroll)
	}
}

func TestPersonalLanguages(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	tt := ui.NewTester(m.View, 800, 620)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		if lang == "zh-Hans" || lang == "de" || lang == "ar" {
			tt.Advance(350 * time.Millisecond)
			tt.Frame()
			testui.Capture(t, tt, "woody-start-"+lang)
		}
		for _, s := range []string{"安排今天的优先级", "整理会议笔记", "拆解项目需求", "发送问题", "选择仓库目录…"} {
			b, ok := tt.Find(locale.Text(lang, s))
			if !ok || b.W < 24 || b.H < 24 || b.X < 0 || b.X+b.W > 801 || b.Y+b.H > 621 {
				t.Errorf("%s %s unreachable %+v", lang, s, b)
			}
		}
	}
}

func TestProjectNextAction(t *testing.T) {
	m := workspaceModel(t)
	m.mu.Lock()
	m.draft = "add Sub"
	m.SubmitDraft()
	m.mu.Unlock()
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	m.mu.Lock()
	m.page = pageOverview
	m.mu.Unlock()
	tt := ui.NewTester(m.View, 1180, 800)
	tt.Frame()
	if !tt.HasText("计划已就绪。请核对步骤，确认后开始执行。") || tt.HasText("本轮尚未验收") {
		t.Fatal("incorrect status while awaiting confirmation")
	}
	clickSave(t, tt, "回到当前任务")
	if m.page != pageDM || m.sessionState() != core.StatePlanned {
		t.Fatal("navigation must not confirm")
	}
	m.ConfirmPlan()
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	m.mu.Lock()
	m.page = pageOverview
	m.mu.Unlock()
	tt.Frame()
	clickSave(t, tt, "查看审查")
	if m.page != pageDM || m.sessionState() != core.StateReviewing {
		t.Fatal("navigation must not accept")
	}
}

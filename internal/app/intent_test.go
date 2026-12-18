package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/core"
	"woody/internal/locale"
	"woody/internal/workspace"
)

func TestKeyboardIntent(t *testing.T) {
	m := workspaceModel(t)
	m.draft = "实现 Sub。"
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyEnter)
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	tt.Frame()
	tt.KeyRepeat(ui.Cmd, ui.KeyEnter)
	tt.KeyRepeat(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if m.sessionState() != core.StatePlanned {
		t.Fatal("submit/repeat ran the plan")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	tt.Frame()
	for _, mod := range []ui.Modifiers{ui.Cmd, ui.Cmd | ui.Shift} {
		tt.KeyRepeat(mod, ui.KeyEnter)
		tt.Key(mod, ui.KeyEnter)
		tt.Frame()
		if m.sessionState() != core.StateReviewing || m.confirmKeep {
			t.Fatal("execution shortcut accepted the review")
		}
	}
	if err := tt.Click("保留改动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if m.sessionState() != core.StateKept {
		t.Fatal("explicit acceptance failed")
	}
}

func TestNarrowProviderNavigation(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.page = pageProvider
	tt := ui.NewTester(m.View, 600, 560)
	for _, lang := range locale.Tags() {
		tt.SetLocale(lang)
		if lang == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		for _, width := range []int{600, 740, 960} {
			tt.SetSize(width, 560)
			tt.Frame()
			for _, key := range []string{"新建成员", "仅保存", "提示词", "外观"} {
				text := locale.Text(lang, key)
				b, ok := tt.AccessByRole(ui.RoleButton, text)
				if !ok || b.Bounds.W < 24 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > float32(width)+.5 {
					t.Errorf("%s %d %s: %+v", lang, width, text, b.Bounds)
				}
			}
		}
	}
	tt.SetSize(640, 560)
	tt.SetLocale("zh-Hans")
	tt.SetDirection(ui.LeftToRight)
	tt.Frame()
	clickSave(t, tt, "成员与目录")
	if !m.compactCatalog || !tt.HasText("搜索模型") {
		t.Fatal("catalog inaccessible")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.page != pageProvider || m.compactCatalog {
		t.Fatal("Escape closed the editor with the catalog")
	}
}

func TestCompactBoardToggle(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageBoard
	m.taskRecords = []workspace.TaskRecord{{ID: "r", Status: "reviewing", Description: "Review callback"}}
	tt := ui.NewTester(m.View, 1100, 760)
	tt.Frame()
	clickSave(t, tt, "Review callback")
	if m.boardDetail != "r" {
		t.Fatal("missing selected task")
	}
	// The same board label is also used by the global navigation.
	for _, item := range tt.AccessAll() {
		if item.Name == "协作板" && item.Role == ui.RoleButton && item.Bounds.Y > 600 {
			r := item.Bounds
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			break
		}
	}
	tt.Frame()
	if m.boardLayout != "columns" || m.boardDetail != "r" {
		t.Fatal("changing layout lost the active task")
	}
	clickSave(t, tt, "任务列表")
	if m.boardLayout != "list" || m.boardDetail != "r" {
		t.Fatal("list was not restored")
	}
}

func TestPanoramaSleeps(t *testing.T) {
	for _, mode := range []string{"inactive", "command", "reduced"} {
		m := NewModel(t.TempDir() + "/providers.json")
		m.commandOpen = mode == "command"
		n := 0
		tt := ui.NewTester(func(c *ui.Context) { n++; m.View(c) }, 960, 640)
		tt.SetPreferences(ui.Preferences{ReduceMotion: mode == "reduced"})
		tt.Frame()
		if mode == "command" {
			// Move off the search field so the caret blink isn't counted as landscape motion.
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			if !m.commandOpen {
				t.Fatal("expected palette to remain open")
			}
		}
		if mode == "inactive" {
			tt.SetWindowActive(false)
		}
		tt.Advance(500 * time.Millisecond)
		n = 0
		tt.Advance(2 * time.Second)
		if n != 0 {
			t.Errorf("%s: %d idle frames", mode, n)
		}
	}
}

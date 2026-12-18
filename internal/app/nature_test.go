package app

import (
	"os"
	"path/filepath"
	"testing"
	"woody/internal/locale"

	"github.com/egoist/mygo/ui"
)

func TestAppearancePicker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	systemDark := m.themeDark
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if m.cachedScene != "forest" {
		t.Fatal("expected the forest default")
	}
	click("主题")
	for _, scene := range landscapes {
		click(scene.Name)
		for _, mode := range []string{"浅色", "深色"} {
			click(mode)
			dark := mode == "深色"
			if m.themeDark != dark || m.cachedScene != scene.ID || m.cachedTheme.Accent != ui.Hex(scene.Tokens(dark).Action.BrandBg) {
				t.Fatalf("theme did not update for %s / %s", scene.Name, mode)
			}
		}
	}
	click("大海")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.themeOpen {
		t.Fatal("Escape should dismiss appearance settings")
	}
	if got := NewModel(path).appearance; got != (appearance{Scene: "ocean", Mode: "dark"}) {
		t.Fatalf("preferences not restored: %+v", got)
	}
	click("主题")
	click("跟随系统")
	click("完成")
	if m.themeOpen || m.themeDark != systemDark || NewModel(path).appearance.Mode != "" {
		t.Fatal("system appearance not restored")
	}
}

func TestAppearanceFallback(t *testing.T) {
	dir := t.TempDir()
	for _, data := range []string{"{", `{"scene":"unknown","mode":"unknown"}`} {
		if err := os.WriteFile(filepath.Join(dir, "appearance.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		m := NewModel(filepath.Join(dir, "providers.json"))
		if m.appearance.landscape().ID != "forest" || m.appearance.Mode != "" {
			t.Fatal("invalid preferences must fall back to defaults")
		}
		m.appearancePath = dir // Cannot replace a directory with a preferences file.
		m.setAppearance(appearance{Scene: "dunes"})
		if m.appearanceErr == "" || m.appearance.Scene != "dunes" {
			t.Fatal("failed save must leave the chosen theme active and warn")
		}
	}
}

func TestToolbarGeometry(t *testing.T) {
	for _, width := range []int{840, 960, 1024, 1120, 1280, 1440} {
		m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
		m.SetDemo("dm")
		tt := ui.NewTester(m.View, width, 720)
		tt.Frame()
		var prev float32
		for _, name := range []string{"对话", "协作板", "交付物", "专注", "主题", locale.Shortcut("Ctrl K")} {
			role := ui.RoleButton
			if name == "对话" || name == "协作板" || name == "交付物" {
				role = ui.RoleTab
			}
			item, ok := tt.AccessByRole(role, name)
			r := item.Bounds
			centerY := r.Y + r.H/2
			if !ok || r.X < prev || r.X+r.W > float32(width) || centerY < 19 || centerY > 21 || r.W < 32 || r.H < 32 {
				t.Fatalf("width %d: misplaced %s button %+v", width, name, r)
			}
			if name == "协作板" {
				if d := r.X + r.W/2 - float32(width)/2; d < -1 || d > 1 {
					t.Fatalf("width %d: navigation off center by %g", width, d)
				}
			}
			prev = r.X + r.W
		}
	}
}

func TestTypographySelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	tt := ui.NewTester(m.View, 1024, 720)
	tt.SetLocale("en")
	tt.Frame()
	clickSave(t, tt, "Theme", "Typography", "Lato", "Inter", "IBM Plex Mono", "JetBrains Mono", "Standard", "Relaxed")
	got := m.typePicker.Active
	if got.Latin != "Inter" || got.Code != "JetBrains Mono" || got.Tracking != 2 || NewModel(path).typePicker.Active != got {
		t.Fatalf("typography not restored: %+v", got)
	}
	clickSave(t, tt, "Reset", "Back", "Done")
	if m.themeOpen || m.typePicker.Active.Latin != "" || m.typePicker.Active.Code != "" || m.typePicker.Active.Tracking != 0 || NewModel(path).typePicker.Active != m.typePicker.Active {
		t.Fatal("typography not reset")
	}
}

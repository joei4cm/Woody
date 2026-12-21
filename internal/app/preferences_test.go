package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/testui"
)

func TestConnectionPreferences(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.fixture = true
	m.openPreferences(settingsHome)
	tt := ui.NewTester(m.View, 1140, 760)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	for _, label := range []string{"本机 CLI", "模型 API", "桌面应用", "关于与更新"} {
		if !tt.HasText(label) {
			t.Fatalf("missing settings entry %q: %v", label, tt.Texts())
		}
	}
	testui.Capture(t, tt, "woody-settings")
	clickSave(t, tt, "关于与更新")
	tt.Frame()
	if !tt.HasText("检查更新") {
		t.Fatal("opening settings should only show the update controls")
	}
	clickSave(t, tt, "模型 API")
	tt.Frame()
	testui.Capture(t, tt, "woody-sources")
	m.editPrompt, m.approval = "private", "scope"
	m.route = map[string]string{"image": "other/image"}
	clickSave(t, tt, "OpenAI")
	if m.prefs.open || m.editExecKind != "provider" || m.editProvider != "openai" || m.editPrompt != "" || m.approval != "" || len(m.route) != 0 {
		t.Fatal("connection inherited previous member settings")
	}
	m.setupSource("codex", "Codex", true)
	if m.editExecCLI != "codex" || m.editExecKind != "cli" || m.editName != "Codex" {
		t.Fatal("CLI selection lost")
	}
}

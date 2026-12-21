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

func TestNewConversationSetup(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.page = pageResearch
	m.newNotebook()
	n := m.research.current
	tt := ui.NewTester(m.View, 1000, 680)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "woody-new")
	if !tt.HasText("本机 CLI") || !tt.HasText("模型 API") {
		t.Fatal("setup should be visible without a second click")
	}
	n.draft = "保留这条草稿"
	clickSave(t, tt, "模型 API")
	if !m.prefs.open || m.prefs.section != settingsAPI || n.draft != "保留这条草稿" {
		t.Fatal("setup lost draft")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	clickSave(t, tt, "收起")
	if tt.HasText("模型 API") || !tt.HasText("配置成员") {
		t.Fatal("setup not collapsed")
	}
	clickSave(t, tt, "配置成员", "演示")
	if n.draft != "保留这条草稿" || n.cancel != nil || len(n.turns) != 0 || !n.sample {
		t.Fatal("demo affected notebook")
	}
}

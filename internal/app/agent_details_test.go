package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/discover"
	"woody/internal/provider"
	"woody/internal/testui"
)

func TestAgentDetailsUX(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.fixture = true
	m.page = pageProvider
	m.own = []provider.ConfiguredAgent{
		{ID: "dev", DisplayName: "Mika", Role: "实现工程师", ExecKind: "cli", ExecCLI: "codex", CLIModel: "gpt-5.4", SystemPrompt: "先定位受影响的接口和调用者，沿用现有抽象。保持兼容，补充覆盖行为变化的最小测试。"},
		{ID: "qa", DisplayName: "Kai", Role: "代码审查", ExecKind: "provider", ProviderID: "ollama", ModelID: "qwen3-coder", SystemPrompt: "按影响排序，给出问题位置、触发条件、用户影响和最小修复建议。"},
	}
	m.agents = []discover.Agent{{ID: "codex", Name: "Codex", Status: discover.Ready, BinaryPath: "/usr/local/bin/codex"}}
	m.loadEdit("dev")
	m.palPane = true
	tt := ui.NewTester(m.View, 1180, 760)
	tt.SetLocale("zh-Hans")
	shot := func(name string) {
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
		testui.Capture(t, tt, "woody-agent-"+name)
	}
	shot("profile")
	m.settingsTab = 1
	shot("cli")
	m.loadEdit("qa")
	shot("api")
	m.setupSource("openai", "OpenAI", false)
	m.routeEdit.KeyEnv = "WOODY_TEST_API_KEY"
	t.Setenv("WOODY_TEST_API_KEY", "")
	shot("new")
	tt.SetSize(600, 560)
	shot("compact")
}

func TestMemberTogglePreservesDraft(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.setupSource("ollama", "Mika", false)
	m.editModel = "qwen3-coder"
	m.editPrompt = "review only"
	m.SaveProvider()
	if m.saveFailed || m.editingID == "" {
		t.Fatal(m.saveNotice)
	}
	m.editPrompt = "unsaved"
	m.routeEdit.Edit = true
	for _, off := range []bool{true, false} {
		m.SetAgentDisabled(off)
		saved, err := m.store.List()
		if err != nil || len(saved) != 1 || saved[0].Disabled != off || saved[0].Route.Edit || saved[0].SystemPrompt != "review only" || m.editPrompt != "unsaved" || !m.routeEdit.Edit {
			t.Fatal("toggle persisted unrelated configuration or discarded edits", err, m.saveNotice)
		}
	}
	m.DeleteProvider()
	if len(m.own) != 0 || m.editingID != "" || m.editPrompt == "unsaved" {
		t.Fatal("deleted agent still in editor")
	}
	if newAgentID() == newAgentID() {
		t.Fatal("duplicate member identity")
	}
}

func TestChatRequiresConfiguredMember(t *testing.T) {
	m := NewModel(t.TempDir() + "/providers.json")
	m.page = pageProvider
	m.setupSource("openai", "Mika", false)
	m.editModel = "gpt-5.4"
	m.routeEdit.KeyEnv = "WOODY_TEST_API_KEY"
	t.Setenv(m.routeEdit.KeyEnv, "")
	m.saveAndChat()
	if m.chatSetupProblem() == "" || m.page != pageProvider || m.editingID != "" {
		t.Fatal("missing key must prevent opening chat")
	}
	m.SaveProvider()
	if m.saveFailed || m.editingID == "" {
		t.Fatal("allow saving incomplete credentials", m.saveNotice)
	}
}

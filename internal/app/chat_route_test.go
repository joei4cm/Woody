package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/provider"
)

func TestChatRouteUI(t *testing.T) {
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected default provider") })
	received := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		received <- string(data)
		io.WriteString(w, `{"choices":[{"message":{"content":"alternate"}}]}`)
	}))
	defer s.Close()
	donor := &m.own[1]
	donor.ProviderID = "local"
	donor.Route = provider.Route{Base: s.URL, Protocol: provider.Chat, Edit: true}
	donor.SystemPrompt = "DONOR_PROMPT"
	m.own[0].SystemPrompt = "MEMBER_PROMPT"
	m.thread().mode = askMode
	tt := ui.NewTester(m.View, 1050, 720)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型", "跟随成员  ·  ollama", "测试工程师  ·  local")
	d := m.picker
	if d.options.Source != "provider:qa" || d.cfg.ModelID != "original-1" {
		t.Fatal("wrong source", d)
	}
	d.options.Effort, d.options.Output, d.options.Context = "high", "222", "16384"
	d.options.NoStream = true
	clickSave(t, tt, "应用模型", "发送任务")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if m.toolError != "" {
		t.Fatal(m.toolError)
	}
	select {
	case body := <-received:
		for _, key := range []string{"MEMBER_PROMPT", "PRIVATE_CHAT", "original-1", `"reasoning_effort":"high"`, `"max_tokens":222`, `"stream":false`} {
			if !strings.Contains(body, key) {
				t.Error("missing", key)
			}
		}
		if strings.Contains(body, "DONOR_PROMPT") || strings.Contains(body, `"tools":`) {
			t.Fatal("leaked member settings")
		}
	default:
		t.Fatal("no request")
	}
	if m.own[0].ModelID != "original-0" || len(m.thread().turns) != 2 {
		t.Fatal("mutated defaults or lost history")
	}
	m.thread().mode = executeMode
	if a, _ := m.chatModel(); a.ModelID != "original-0" || !a.Route.Edit {
		t.Fatal("execution route changed")
	}
	m.thread().mode = planMode
	if a, _ := m.chatModel(); a.Route.Edit || a.ModelID != "original-1" {
		t.Fatal("wrong plan route")
	}
	donor.Route.Base += "/different"
	if !m.chatBlocked() {
		t.Fatal("silently retargeted")
	}
	m.thread().resetModel()
	if m.chatBlocked() {
		t.Fatal("default not restored")
	}
}
func TestChatRouteRemote(t *testing.T) {
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(data), `"temperature":0.3`) || !strings.Contains(string(data), "temporary") {
			t.Error("missing chat parameters")
		}
		io.WriteString(w, `{"content":[{"text":"done"}]}`)
	})
	m.draft = ""
	m.thread().mode = askMode
	c := grantWork(t, m, true)
	o := link.Operation{Kind: "send", Mode: "plan", Model: "temporary", Text: "outline", Chat: link.ChatOptions{Source: "provider:qa", Temperature: "0.3", Context: "20000", Output: "500", NoStream: true}}
	operate(t, c, o)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	snap := fetchWork(t, c)
	if snap.Work.Chat != o.Chat || snap.Work.Model != o.Model {
		t.Fatal("round trip")
	}
	for _, bad := range []link.ChatOptions{{Source: "/tmp/agent"}, {Source: "preset:custom"}, {Source: "provider:unknown"}, {Temperature: "1.2"}, {Context: "42", Output: "43"}, {Effort: "--flag"}} {
		o.Revision = snap.Work.Revision
		o.Chat = bad
		if err := c.Send(t.Context(), link.Command{Op: &o}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
func TestChatRouteHistory(t *testing.T) {
	turns := []turn{{"old", "first", false}, {"new", "最近的回答", false}}
	budget := utf8.RuneCountInString(historyTurn(turns[1])) + 2
	got, err := fitHistory(turns, "引用", budget)
	if err != nil || got != historyTurn(turns[1])+"引用" {
		t.Fatal(got, err)
	}
	if _, err := fitHistory(turns, "引用", 1); err == nil {
		t.Fatal("missing explicit reference")
	}
}
func TestSubscriptionDraft(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageProvider
	m.loadEdit("dev")
	m.cliArgs = "--old"
	tt := ui.NewTester(m.View, 1080, 740)
	tt.Frame()
	clickSave(t, tt, "订阅", "xAI · Grok Build")
	if m.cliArgs != "" || m.editExecCLI != "grok" || m.own[0].ExecCLI != "claude" || m.settingsTab != 1 {
		t.Fatal("wrong subscription draft")
	}
}
func TestCompactDensityPreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.json")
	m := NewModel(path)
	if m.Density() != densityCompact {
		t.Fatal(m.Density())
	}
	m.setDensity(densityComfortable)
	if NewModel(path).Density() != densityComfortable {
		t.Fatal("lost density")
	}
}

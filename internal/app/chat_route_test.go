package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/modelopts"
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
	clickSave(t, tt, "选择 original-1", "推理强度 · 高", "更多参数", "关闭流式回复")
	field, ok := tt.AccessByRole(ui.RoleTextField, "输出上限")
	if !ok {
		t.Fatal("missing output field")
	}
	tt.ClickAt(field.Bounds.X+12, field.Bounds.Y+10)
	tt.Type("222")
	tt.Frame()
	if got := m.thread().options; got.Output != "222" {
		t.Fatalf("input %v, applied %v, bounds %v", d.options, got, field.Bounds)
	}
	clickSave(t, tt, "任务描述", "发送任务")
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
		io.WriteString(w, `{"content":[{"text":"done"}],"usage":{"total_tokens":4097},"context_window":8192}`)
	})
	m.draft = ""
	m.thread().mode = askMode
	c := grantWork(t, m, true)
	o := link.Operation{Kind: "send", Mode: "plan", Model: "temporary", Text: "outline", Chat: link.ChatOptions{Source: "provider:qa", Temperature: "0.3", Output: "500", NoStream: true}}
	operate(t, c, o)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	snap := fetchWork(t, c)
	if snap.Work.Window != (link.ContextUsage{Size: 8192, Used: 4097, Reported: true}) {
		t.Fatal(snap.Work.Window)
	}
	if snap.Work.Chat != o.Chat || snap.Work.Model != o.Model {
		t.Fatal("round trip")
	}
	for _, bad := range []link.ChatOptions{{Source: "/tmp/agent"}, {Source: "preset:custom"}, {Source: "provider:unknown"}, {Temperature: "1.2"}, {Context: "65536"}, {Effort: "--flag"}} {
		o.Revision = snap.Work.Revision
		o.Chat = bad
		if err := c.Send(t.Context(), link.Command{Op: &o}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
func TestChatRouteHistory(t *testing.T) {
	turns := []turn{{"old", "first", false, ""}, {"new", "最近的回答", false, ""}}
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

func TestChatRouteMenu(t *testing.T) {
	m := workbenchFixture(t, func(http.ResponseWriter, *http.Request) { t.Error("browsing a menu sent a request") })
	m.thread().mode = askMode
	m.thread().turns = []turn{{"question", "answer", false, ""}}
	m.draft = "keep this draft"
	tt := ui.NewTester(m.View, 1280, 720)
	tt.Frame()
	for _, width := range []int{1280, 880} {
		tt.SetSize(width, 720)
		tt.Frame()
		before, _ := tt.Find("任务描述")
		clickSave(t, tt, "切换私聊模型")
		menu, ok := tt.AccessByRole(ui.RoleMenu, "切换私聊模型")
		after, _ := tt.Find("任务描述")
		_, dialog := tt.AccessByRole(ui.RoleDialog, "")
		if !ok || dialog || before != after || menu.Bounds.Y+menu.Bounds.H > after.Y || menu.Bounds.Y+menu.Bounds.H < after.Y-30 {
			t.Fatalf("menu %v, composer %v -> %v, modal %t", menu.Bounds, before, after, dialog)
		}
		row, ok := tt.Find("选择 original-1")
		if !ok {
			t.Fatal("missing model row")
		}
		tt.Move(row.X+20, row.Y+10)
		tt.Frame()
		level, ok := tt.Find("推理强度 · 高")
		if !ok || level.X < 0 || level.X+level.W > float32(width) || m.thread().source != "" {
			t.Fatalf("hover changed selection or submenu clipped: %v", level)
		}
		clickSave(t, tt, "选择 original-1", "推理强度 · 高")
		if m.thread().model != "original-1" || m.thread().options.Effort != "high" {
			t.Fatal("reasoning menu did not select the model")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if m.picker.open || m.draft != "keep this draft" {
			t.Fatal("menu didn't close cleanly")
		}
		clickSave(t, tt, "切换私聊模型", "跟随成员")
		if m.thread().source != "" {
			t.Fatal("default not restored")
		}
	}
}

func TestChatRouteMenuKeyboard(t *testing.T) {
	m := workbenchFixture(t, func(http.ResponseWriter, *http.Request) { t.Error("menu made a request") })
	m.thread().mode = planMode
	tt := ui.NewTester(m.View, 1120, 760)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型")
	setEffort(t, tt, 1.0/3)
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if m.thread().options.Effort != "high" {
		t.Fatalf("effort %v", m.thread().options)
	}
	tt.ClickAt(5, 5)
	tt.Frame()
	if m.picker.open {
		t.Fatal("press outside menu should dismiss it")
	}
}

func TestChatRouteWindow(t *testing.T) {
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/models" {
			io.WriteString(w, `{"data":[{"id":"original-0","context_length":100000},{"id":"original-1","context_window":128000}]}`)
			return
		}
		io.WriteString(w, `{"content":[{"text":"done"}],"usage":{"input_tokens":20000,"output_tokens":5000}}`)
	})
	m.thread().mode = askMode
	tt := ui.NewTester(m.View, 1280, 720)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型")
	if _, ok := tt.Find("32,768 tokens"); ok {
		t.Fatal("preflight fallback exposed")
	}
	clickSave(t, tt, "获取模型")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.picker.loading })
	tt.Frame()
	if _, ok := tt.Find("100,000 tokens"); !ok {
		t.Fatal(m.picker.notice, m.modelLimits)
	}
	clickSave(t, tt, "任务描述", "发送任务")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	tt.Frame()
	clickSave(t, tt, "切换私聊模型")
	if _, ok := tt.Find("剩余 75,000"); !ok {
		t.Fatal(m.toolError, m.thread().sample)
	}
	before, _ := tt.Find("选择 original-1")
	clickSave(t, tt, "选择 original-1")
	if after, _ := tt.Find("选择 original-1"); before.Y != after.Y {
		t.Fatal("model row moved on switch", before, after)
	}
	if _, ok := tt.Find("剩余 75,000"); ok {
		t.Fatal("stale sample")
	}
	if _, ok := tt.Find("128,000 tokens"); !ok {
		t.Fatal("missing new model window")
	}
}

func TestWindowCLI(t *testing.T) {
	for _, tc := range []struct {
		cli, data  string
		used, size int
	}{
		{"claude", `{"type":"result","result":"answer","usage":{"input_tokens":5,"cache_read_input_tokens":30,"cache_creation_input_tokens":5,"output_tokens":10},"modelUsage":{"sonnet":{"contextWindow":200000}}}`, 50, 200000},
		{"codex", `{"type":"item.completed","item":{"type":"reasoning","text":"secret"}}
{"type":"item.completed","item":{"type":"agent_message","text":"answer"}}
{"type":"turn.completed","usage":{"input_tokens":20,"cached_input_tokens":15,"output_tokens":5}}`, 25, 0},
		{"pi", "answer", 0, 0},
	} {
		r, err := cliReply(tc.cli, []byte(tc.data))
		if err != nil || r.Text != "answer" || r.Usage.Reported != (tc.used > 0) || r.Usage.Used != tc.used || r.Usage.Window != tc.size {
			t.Fatal(tc.cli, r, err)
		}
	}
}

func TestChatRouteCodexWindow(t *testing.T) {
	m := collaborationModel(t)
	bin := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
cat >/dev/null
printf '%s' "$*"
`), 0700); err != nil {
		t.Fatal(err)
	}
	a := provider.ConfiguredAgent{ID: "dev", DisplayName: "Dev", ExecKind: "cli", ExecCLI: "codex", CLIModel: "gpt-6.3-astra", CLIPath: bin}
	m.own[0] = a
	m.thread().mode = askMode
	m.codexModels = modelopts.Catalog{"gpt-6.3-astra": {Standard: 400000, Extended: 1000000, Efforts: "low medium high xhigh max"}, "gpt-5.5": {Standard: 272000}}
	tt := ui.NewTester(m.View, 880, 600)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型", "选择 gpt-6.3-astra")
	setEffort(t, tt, 4.0/5)
	clickSave(t, tt, "1M")
	if got := m.thread().options; got.Window != 1000000 || got.Effort != "xhigh" {
		t.Fatal(got, m.picker.notice)
	}
	if _, found := tt.Find("任务描述"); !found {
		t.Fatal("lost composer")
	}
	cfg, cli, err := m.resolvedChat()
	if err != nil || cfg.Route.Context != 1000000 {
		t.Fatal(cfg, err)
	}
	res, err := readReply(t.Context(), cli, bin, cfg, "role", "question", nil)
	for _, option := range []string{"--model gpt-6.3-astra", `model_reasoning_effort="xhigh"`, "model_context_window=1000000", "--sandbox read-only"} {
		if err != nil || !strings.Contains(res.Text, option) {
			t.Fatal(res, err)
		}
	}
	clickSave(t, tt, "400K")
	if m.thread().options.Window != 400000 {
		t.Fatal(m.thread().options)
	}
	clickSave(t, tt, "选择 gpt-5.5")
	if m.thread().options.Window != 0 || m.thread().options.Effort != "" {
		t.Fatal("stale overrides")
	}
	if _, ok := tt.Find("1M"); ok {
		t.Fatal("unexpected window option")
	}
	if _, _, err = m.resolvedChat(); err != nil {
		t.Fatal(err)
	}
	if _, err = m.tune(a, "codex", "gpt-6.3-astra", link.ChatOptions{Window: 512000}); err == nil {
		t.Fatal("accepted arbitrary cloud limit")
	}
	if _, err = m.tune(a, "codex", "gpt-5.5", link.ChatOptions{Window: 1000000}); err == nil {
		t.Fatal("accepted another model's settings")
	}
	if m.own[0].Route.Window != 0 {
		t.Fatal("changed member defaults")
	}
}

func TestChatRouteLocalWindow(t *testing.T) {
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	a := &m.own[0]
	a.Route = provider.Route{Protocol: provider.Chat}
	m.localLimits = map[string]localProbe{localKey(*a): {limit: 65536, retry: time.Now().Add(time.Hour)}}
	m.thread().mode = askMode
	tt := ui.NewTester(m.View, 1000, 720)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型")
	slider, ok := tt.AccessByRole(ui.RoleSlider, "上下文窗口")
	if !ok {
		t.Fatal("no local range")
	}
	r := slider.Bounds
	tt.ClickAt(r.X+r.W*.75, r.Y+10)
	tt.Frame()
	n := m.thread().options.Window
	if n < 32768 || n > 65536 {
		t.Fatal(n, r, m.picker.notice)
	}
	cfg, _, err := m.resolvedChat()
	if err != nil || cfg.Route.Window != n || cfg.Route.Context != n {
		t.Fatal(cfg, err)
	}
	for _, bad := range []int{-1, 512, 65537} {
		if _, err = m.tune(*a, "", "", link.ChatOptions{Window: bad}); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	clickSave(t, tt, "上下文窗口 · 自动")
	if m.thread().options.Window != 0 {
		t.Fatal("automatic mode still overrides num_ctx")
	}
}

func TestChatRoutePairedWindow(t *testing.T) {
	m := collaborationModel(t)
	bin := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
 cat >/dev/null
 case "$*" in
 *model_context_window=1000000*) echo '{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}'
 echo '{"type":"turn.completed","usage":{"input_tokens":390,"output_tokens":10}}';;
 *) exit 1;;
 esac`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	m.own[0] = provider.ConfiguredAgent{ID: "dev", DisplayName: "Dev", ExecKind: "cli", ExecCLI: "codex", CLIModel: "gpt-6.3-astra", CLIPath: bin}
	m.draft = ""
	m.thread().mode = askMode
	m.codexModels = modelopts.Catalog{"gpt-6.3-astra": {Standard: 400000, Extended: 1000000}}
	c := grantWork(t, m, true)
	w := fetchWork(t, c).Work
	if w.Codex["gpt-6.3-astra"].Extended != 1000000 || w.Window.Size != 400000 {
		t.Fatal(w.Codex, w.Window)
	}
	o := link.Operation{Kind: "send", Mode: "ask", Text: "test", Chat: link.ChatOptions{Window: 500000}, Revision: w.Revision}
	if err := c.Send(t.Context(), link.Command{Op: &o}); err == nil {
		t.Fatal("accepted arbitrary limit")
	}
	o.Chat.Window = 1000000
	operate(t, c, o)
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if snap := fetchWork(t, c).Work; snap.Window != (link.ContextUsage{Used: 400, Size: 1000000, Reported: true}) {
		t.Fatal(snap.Window, snap.Problem)
	}
}

func setEffort(t *testing.T, tt *ui.Tester, frac float32) {
	t.Helper()
	slider, ok := tt.AccessByRole(ui.RoleSlider, "推理强度")
	if !ok {
		t.Fatal("missing reasoning slider")
	}
	r := slider.Bounds
	tt.ClickAt(r.X+10+(r.W-20)*frac, r.Y+10)
	tt.Frame()
}

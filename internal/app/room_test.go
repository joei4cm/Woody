package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/provider"
)

func TestAPIToolScopeAndUndo(t *testing.T) {
	for _, valid := range []bool{false, true} {
		repo := fixture(t)
		before, _ := os.ReadFile(filepath.Join(repo, "add.go"))
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "replace_text") || !strings.Contains(string(b), "func Add") {
				t.Error("snapshot or tool missing")
			}
			extra := ""
			if !valid {
				extra = `,{"type":"tool_use","name":"replace_text","input":{"path":"add_test.go","old":"package","new":"text"}}`
			}
			fmt.Fprintf(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"a + b","new":"b + a"}}%s]}`, extra)
		}))
		defer server.Close()
		s := core.New(&providerAgent{cfg: provider.ConfiguredAgent{ModelID: "m", Route: provider.Route{Base: server.URL, Edit: true}}})
		_, e := s.OpenRepo(repo)
		if e != nil {
			t.Fatal(e)
		}
		if e = s.DraftTask("change"); e != nil {
			t.Fatal(e)
		}
		if e = s.ConfigureDraft(agent.Verification{Skip: true}, "", []core.ContextRef{{Kind: "path", ID: "add.go"}}); e != nil {
			t.Fatal(e)
		}
		if e = s.Plan(t.Context()); e != nil {
			t.Fatal(e)
		}
		e = s.Confirm(t.Context())
		if valid {
			if e != nil || s.Review() == nil || len(s.Review().Files) != 1 {
				t.Fatalf("%v %+v", e, s.Failure())
			}
			if e = s.Revert(); e != nil {
				t.Fatal(e)
			}
		} else if s.Failure() == nil {
			t.Fatal("unapproved edit accepted")
		}
		after, _ := os.ReadFile(filepath.Join(repo, "add.go"))
		if string(before) != string(after) {
			t.Fatalf("not restored %s", after)
		}
	}
}
func TestGroupChatThroughTaskPlan(t *testing.T) {
	m := collaborationModel(t)
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "PRIVATE") {
			t.Error("DM leaked")
		}
		if strings.Contains(string(b), "replace_text") {
			if strings.HasSuffix(r.URL.Path, "messages") {
				io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add_test.go","old":"TestAdd","new":"TestAddition"}}]}`)
			} else {
				io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"replace_text","arguments":"{\"path\":\"add.go\",\"old\":\"a + b\",\"new\":\"b + a\"}"}}]}}]}`)
			}
			return
		}
		calls = append(calls, string(b))
		if strings.HasSuffix(r.URL.Path, "messages") {
			io.WriteString(w, `{"content":[{"text":"review-qa"}]}`)
			return
		}
		if strings.Contains(string(b), "收束") {
			io.WriteString(w, `{"choices":[{"message":{"content":"任务 · 开发\n任务 · 验证"}}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"design-dev"}}]}`)
	}))
	defer srv.Close()
	for i := range m.own {
		a := &m.own[i]
		a.ExecKind = "provider"
		a.ModelID = "m"
		a.Route = provider.Route{Base: srv.URL, Protocol: []string{provider.Chat, provider.Messages}[i], Edit: true}
	}
	m.thread().proposal = "PRIVATE_PROPOSAL"
	draft := m.draft
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "进入群聊", "开启本机保存", "主持人")
	r := m.groupRoom()
	r.draft = "评审方案"
	tt.Frame()
	clickSave(t, tt, "发送")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if len(r.posts) != 4 || len(calls) != 3 || !strings.Contains(calls[1], "design-dev") || !strings.Contains(calls[2], "review-qa") {
		t.Fatalf("posts %+v", r.posts)
	}
	if m.draft != draft || len(m.thread().turns) != 1 {
		t.Fatal("DM changed")
	}
	m.rooms = nil
	r = m.groupRoom()
	if !r.saved || len(r.posts) != 4 {
		t.Fatal("failed to restore")
	}
	r.query = "任务 · 开发"
	tt.Frame()
	tt.Frame()
	clickSave(t, tt, "引用", "转为任务")
	if !m.teamOpen || r.quote == "" || len(m.jobs) != 2 || m.jobs[1].Goal != "验证" {
		t.Fatalf("jobs %+v", m.jobs)
	}
	m.jobs[0].Scope = "add.go"
	m.jobs[1].Scope = "add_test.go"
	m.planTeam()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
	})
	if m.draft != draft || m.inRoom || m.session.Task().Description != "开发\n验证" || len(calls) != 3 {
		t.Fatal("should stop at plan with private draft intact")
	}
	m.ConfirmPlan()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.taskRecords[0].Status == string(core.StateReviewing) || m.sessionState() == core.StateFailed
	})
	if rev := m.session.Review(); rev == nil || len(rev.Files) != 2 {
		t.Fatalf("review missing: %+v", m.session.Failure())
	}
	m.Keep()
	if m.draft != draft || m.thread().proposal != "PRIVATE_PROPOSAL" || len(m.thread().turns) != 1 {
		t.Fatal("group task overwrote private conversation")
	}
	r.clear()
	if _, err := os.Stat(r.path); !os.IsNotExist(err) {
		t.Fatal("history not cleared")
	}
}
func TestScheduleAndCLIRoom(t *testing.T) {
	r := room{targets: map[string]bool{}}
	people := []speaker{{name: "开发", id: "dev"}, {name: "测试", id: "qa"}}
	for q, n := range map[string]int{"你好": 2, "@测试，检查": 1, "@全体": 2, "@无效": 0} {
		r.draft = q
		list, _ := r.schedule(people)
		if len(list) != n {
			t.Error(q)
		}
	}
	r.mode = "target"
	r.draft = ""
	if _, e := r.schedule(people); e == nil {
		t.Fatal("broadcast")
	}
	bin := filepath.Join(t.TempDir(), "custom-cli")
	if e := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s ' \"$@\"\ncat\n"), 0700); e != nil {
		t.Fatal(e)
	}
	a := provider.ConfiguredAgent{CLIModel: "demo", Effort: "high", CLIArgs: "--write", CLIPath: bin}
	resp, e := readReply(context.Background(), "codex", bin, a, "role", "question", nil)
	if e != nil || !strings.Contains(resp.Text, "--model demo") || !strings.Contains(resp.Text, "read-only") || strings.Contains(resp.Text, "--write") {
		t.Fatal(resp, e)
	}
}

func TestStopDiscussionAndPrivateStorage(t *testing.T) {
	m := collaborationModel(t)
	started := make(chan struct{}, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"incomplete"}}]}`)
		w.(http.Flusher).Flush()
		started <- struct{}{}
		<-r.Context().Done()
	}))
	defer srv.Close()
	for i := range m.own {
		a := &m.own[i]
		a.ExecKind = "provider"
		a.ModelID = "m"
		a.Route = provider.Route{Base: srv.URL, Protocol: provider.Chat}
	}
	m.inRoom = true
	r := m.groupRoom()
	r.draft = "讨论方案"
	m.sendRoom()
	<-started
	m.mu.Lock()
	m.waiting()
	m.mu.Unlock()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if len(r.posts) != 1 || r.stream != "" || len(started) > 0 {
		t.Fatal("saved partial or dispatched further requests")
	}
	if _, e := os.Stat(r.path); !os.IsNotExist(e) {
		t.Fatal("unexpected local history")
	}
	t.Setenv("CUSTOM_KEY_2", "hide-this-key")
	r.saved = true
	r.add(post{Name: "member", Text: "hide-this-key"})
	stat, e := os.Stat(r.path)
	if e != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("history permissions")
	}
	b, _ := os.ReadFile(r.path)
	if strings.Contains(string(b), "hide-this-key") {
		t.Fatal("key persisted")
	}
	r.pause()
	if _, e = os.Stat(r.path); !os.IsNotExist(e) || len(r.posts) != 2 {
		t.Fatal("pause should keep in-memory messages only")
	}
}

func TestMemberGatewaySettings(t *testing.T) {
	m := workspaceModel(t)
	m.NewProvider()
	m.preset("openai")
	m.editName, m.editModel = "评审", "some-model"
	m.routeEdit.KeyEnv = "TEAM_KEY"
	m.outputLimit = "1024"
	m.priceIn, m.priceOut = "2.5", "5"
	m.SaveProvider()
	id := m.editingID
	if id == "" || m.saveFailed {
		t.Fatal(m.saveNotice)
	}
	m.NewProvider()
	m.preset("ollama")
	m.editName, m.editModel = "本地", "local"
	m.SaveProvider()
	m.SelectAgent("provider:" + m.editingID)
	if m.selectedBlocked() {
		t.Fatal("anonymous local model blocked")
	}
	m.loadEdit(id)
	cfg, e := m.editorConfig()
	if e != nil || cfg.Connection().Protocol != provider.Responses || cfg.Route.KeyEnv != "TEAM_KEY" || cfg.Route.MaxOutput != 1024 || cfg.Route.Context != 0 || cfg.Route.InputRate != 2.5 {
		t.Fatal(cfg, e)
	}
	m.routeEdit.KeyEnv = "sk-raw-key"
	m.SaveProvider()
	if !m.saveFailed {
		t.Fatal("accepted plaintext key")
	}
}

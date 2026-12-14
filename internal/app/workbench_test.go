package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/provider"
)

func workbenchFixture(t *testing.T, h http.HandlerFunc) *Model {
	t.Helper()
	m := collaborationModel(t)
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	for i := range m.own {
		a := &m.own[i]
		a.ExecKind, a.ExecCLI, a.ProviderID, a.ModelID = "provider", "", "ollama", fmt.Sprintf("original-%d", i)
		a.Route = provider.Route{Base: s.URL, Protocol: provider.Messages, Edit: true}
	}
	return m
}

func TestIndependentIdeasToReview(t *testing.T) {
	var calls atomic.Int32
	both := make(chan struct{})
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body := string(data)
		if strings.Contains(body, "PRIVATE") || !strings.Contains(body, "如何去重") {
			t.Error("wrong discussion context")
		}
		n := calls.Add(1)
		if n <= 2 {
			if n == 2 {
				close(both)
			}
			select {
			case <-both:
			case <-time.After(3 * time.Second):
				t.Error("proposals serialized")
			}
			if strings.Contains(body, "idea-result") {
				t.Error("peer proposal leaked")
			}
			fmt.Fprintf(w, `{"content":[{"text":"idea-result-%d"}]}`, n)
			return
		}
		if !strings.Contains(body, "idea-result-1") || !strings.Contains(body, "idea-result-2") {
			t.Error("missing proposals")
		}
		io.WriteString(w, `{"content":[{"text":"任务 · @实现工程师 · 去重 · 无\n任务 · @测试工程师 · 验证 · 1"}]}`)
	})
	m.inRoom = true
	r := m.groupRoom()
	r.draft = "如何去重"
	tt := ui.NewTester(m.View, 1060, 820)
	tt.Frame()
	clickSave(t, tt, "头脑风暴", "发送")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
	if len(r.posts) != 4 || r.posts[1].Phase != "idea" || r.posts[3].Phase != "synthesis" || calls.Load() != 3 {
		t.Fatalf("%+v %s", r.posts, r.notice)
	}
	tt.Frame()
	clickSave(t, tt, "核对分工")
	nodes := m.flow.nodes
	if !m.teamOpen || !m.flow.editing || len(nodes) != 2 || nodes[0].Member != "provider:dev" || nodes[1].Member != "provider:qa" || len(nodes[1].After) != 1 || nodes[1].After[0] != 0 || calls.Load() != 3 {
		t.Fatalf("unexpected dispatch %+v", nodes)
	}
}
func TestSuggestionValidation(t *testing.T) {
	m := collaborationModel(t)
	m.own[1].DisplayName = m.own[0].DisplayName
	if !m.suggestedFlow("任务 · @实现工程师 · 开发 · 无\n任务 · @未知 · 测试 · 1") || m.flow.nodes[0].Member != "" || m.flow.nodes[1].Member != "" || m.teamError == "" {
		t.Fatal("ambiguous assignment")
	}
	for _, edge := range []string{"1,1", "2", "0", "x"} {
		if m.suggestedFlow("任务 · @实现工程师 · 开发 · 无\n任务 · @未知 · 测试 · " + edge) {
			t.Fatal(edge)
		}
	}
}
func TestPickModelAndAttachSkillOnce(t *testing.T) {
	var calls atomic.Int32
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.URL.Path == "/models" {
			io.WriteString(w, `{"data":[{"id":"private-model"}]}`)
			return
		}
		data, _ := io.ReadAll(r.Body)
		n := calls.Add(1)
		if !strings.Contains(string(data), "private-model") || strings.Contains(string(data), "review_once") != (n == 1) {
			t.Errorf("wrong model or skill scope on turn %d", n)
		}
		io.WriteString(w, `{"content":[{"text":"ready"}]}`)
	})
	dir := filepath.Join(m.repoPath, ".agents", "skills", "review")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("review_once"), 0600); err != nil {
		t.Fatal(err)
	}
	m.thread().mode = askMode
	tt := ui.NewTester(m.View, 1040, 740)
	tt.Frame()
	clickSave(t, tt, "切换私聊模型", "获取模型")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.picker.loading })
	tt.Frame()
	clickSave(t, tt, "选择 private-model", "应用模型", "项目扩展", "引用到私聊")
	if calls.Load() != 0 || m.thread().extraText == "" {
		t.Fatal("unexpected preview behavior")
	}
	if execution, e := m.contextText(true, false); e != nil || strings.Contains(execution, "review_once") {
		t.Fatal("private extension in execution")
	}
	for _, q := range []string{"review now", "follow up"} {
		m.draft = q
		tt.Frame()
		clickSave(t, tt, "发送任务")
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.waiting == nil })
		if m.thread().extraText != "" || m.toolError != "" {
			t.Fatal(m.toolError)
		}
	}
	if calls.Load() != 2 || len(m.thread().turns) != 3 {
		t.Fatal("lost conversation")
	}
	m.thread().mode = executeMode
	if a, _ := m.chatModel(); a.ModelID != "original-0" {
		t.Fatal("execution changed")
	}
	m.SelectAgent("provider:qa")
	m.thread().mode = askMode
	if a, _ := m.chatModel(); a.ModelID != "original-1" {
		t.Fatal("peer changed")
	}
}

func TestMCPInvocationConsent(t *testing.T) {
	var count atomic.Int32
	m := workbenchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		b, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(b), "notifications/initialized"):
			w.WriteHeader(202)
		case strings.Contains(string(b), "initialize"):
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}`)
		case strings.Contains(string(b), "tools/list"):
			io.WriteString(w, `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"lookup"}]}}`)
		case strings.Contains(string(b), "tools/call"):
			io.WriteString(w, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"reference"}]}}`)
		default:
			t.Error("unexpected model request")
		}
	})
	data := fmt.Sprintf(`{"servers":{"local":{"url":%q}}}`, m.own[0].Route.Base)
	if e := os.WriteFile(filepath.Join(m.repoPath, ".mcp.json"), []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	m.openExtensions()
	d := m.extensions
	m.runMCP(d, false)
	if d.cancel != nil || count.Load() != 0 {
		t.Fatal("connection without trust")
	}
	perform := func(call bool) {
		m.mu.Lock()
		m.runMCP(d, call)
		m.mu.Unlock()
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return d.cancel == nil })
		if d.problem != "" {
			t.Fatal(d.problem)
		}
	}
	d.trust = true
	perform(false)
	m.runMCP(d, true)
	if d.cancel != nil || count.Load() != 3 {
		t.Fatal("called without confirmation")
	}
	d.confirm = true
	perform(true)
	if d.confirm || d.result != "reference" || m.thread().extraText != "" || count.Load() != 6 {
		t.Fatal("result attached automatically or consent reused")
	}
}

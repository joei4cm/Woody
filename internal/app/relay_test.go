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

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/provider"
)

func TestAutoRelayAPIToCLIToAPI(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("reviewFailure=", fail), func(t *testing.T) {
			m := collaborationModel(t)
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				data := string(b)
				if strings.Contains(data, "PRIVATE") || strings.Contains(data, "replace_text") {
					t.Error("unexpected private data or writer tool")
				}
				switch calls.Add(1) {
				case 1:
					if !strings.Contains(data, "接力规划") || !strings.Contains(data, "实现支付") {
						t.Error("planning prompt")
					}
					io.WriteString(w, `{"choices":[{"message":{"content":"planner-ticket"}}]}`)
				case 2:
					if !strings.Contains(data, "主机统一验证结果") {
						t.Error("no verification evidence")
					}
					if !strings.Contains(data, "接力复核") || !strings.Contains(data, "+package tiny") || !strings.Contains(data, "implementation.go") || !strings.Contains(data, "writer-receipt") || !strings.Contains(data, "planner-ticket") {
						t.Error("review missing upstream code or notes", data)
					}
					if fail {
						w.WriteHeader(503)
						return
					}
					io.WriteString(w, `{"content":[{"text":"review-receipt"}]}`)
				default:
					t.Error("unapproved call")
				}
			}))
			defer srv.Close()
			bin := m.agents[0].BinaryPath
			if err := os.WriteFile(bin, []byte(`#!/bin/sh
case "$2" in *PRIVATE*) exit 40;; *planner-ticket*) :;; *) exit 41;; esac
printf 'package tiny\n' > implementation.go
printf '%s\n' '{"type":"result","result":"writer-receipt"}'
`), 0700); err != nil {
				t.Fatal(err)
			}
			m.own[1] = provider.ConfiguredAgent{ID: "qa", DisplayName: "测试", Role: "review", ProviderID: "anthropic", ModelID: "x", Route: provider.Route{Base: srv.URL, Protocol: provider.Messages}}
			m.own = append(m.own, provider.ConfiguredAgent{ID: "plan", DisplayName: "架构", Role: "架构规划", ProviderID: "deepseek", ModelID: "y", Route: provider.Route{Base: srv.URL, Protocol: provider.Chat}})
			m.newWorkgroupName = "跨供应商"
			m.newWorkgroupMembers = map[string]bool{"provider:dev": true, "provider:qa": true, "provider:plan": true}
			m.CreateWorkgroup()
			m.thread().proposal = "PRIVATE_PLAN"
			m.draft = "实现支付接口"
			tt := ui.NewTester(m.View, 1024, 720)
			tt.Frame()
			clickSave(t, tt, "自动接力")
			if !m.relay || m.planner != "provider:plan" || m.reviewer != "provider:qa" || len(m.steps) != 1 || m.steps[0].Member != "provider:dev" {
				t.Fatalf("%+v", m.relayPlan)
			}
			clickSave(t, tt, "核对接力")
			waitFor(t, func() bool {
				m.mu.Lock()
				defer m.mu.Unlock()
				return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
			})
			if calls.Load() != 0 || len(m.batch.Jobs) != 3 || m.batch.Jobs[2].After[0] != 1 {
				t.Fatal("invalid plan")
			}
			m.ConfirmPlan()
			waitFor(t, func() bool {
				m.mu.Lock()
				defer m.mu.Unlock()
				s := m.taskRecords[0].Status
				return s == string(core.StateReviewing) || s == string(core.StateFailed)
			})
			if calls.Load() != 2 {
				t.Fatalf("calls %d, failure %+v", calls.Load(), m.session.Failure())
			}
			if fail {
				if m.session.Failure() == nil {
					t.Fatal("review failure not propagated")
				}
			} else {
				rev := m.session.Review()
				if rev == nil || len(rev.Files) != 1 || rev.TestStatus != core.TestPassed || !strings.Contains(rev.Answer, "review-receipt") {
					t.Fatalf("%+v, %+v", rev, m.session.Failure())
				}
				if e := m.session.Revert(); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := os.Stat(filepath.Join(m.repoPath, "implementation.go")); !os.IsNotExist(e) {
				t.Fatal("failed or reverted relay left files")
			}
		})
	}
}
func TestMessageToolbarAndAside(t *testing.T) {
	m := collaborationModel(t)
	seen := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen <- string(b)
		io.WriteString(w, `{"content":[{"text":"aside-only-answer"}]}`)
	}))
	defer s.Close()
	m.own[0] = provider.ConfiguredAgent{ID: "dev", DisplayName: "开发", ModelID: "x", Route: provider.Route{Base: s.URL, Edit: true}}
	m.inRoom = true
	r := m.groupRoom()
	r.draft = "draft untouched"
	r.add(post{Text: "OTHER_PRIVATE", Name: "我"})
	r.add(post{ID: "provider:dev", Name: "开发", Text: "single-message"})
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	r.query = "single-message"
	tt.Frame()
	clickSave(t, tt, "旁问")
	a := m.aside
	if a == nil {
		t.Fatal("aside did not open")
	}
	a.question = "just this"
	tt.Frame()
	clickSave(t, tt, "发送旁问")
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return a.cancel == nil })
	b := <-seen
	if strings.Contains(b, "PRIVATE") || strings.Contains(b, "replace_text") || !strings.Contains(b, "single-message") || !strings.Contains(b, "just this") {
		t.Fatal(b)
	}
	if a.answer != "aside-only-answer" {
		t.Fatal(a.problem)
	}
	tt.Frame()
	clickSave(t, tt, "关闭旁问")
	if r.draft != "draft untouched" || len(r.posts) != 2 || m.aside != nil || len(m.thread().turns) != 1 {
		t.Fatal("side conversation leaked")
	}
	clickSave(t, tt, "回复")
	q, err := r.schedule(m.speakers())
	if err != nil || len(q) != 1 || q[0].id != "provider:dev" || !strings.Contains(r.quote, "single-message") {
		t.Fatal(q, err)
	}
}

func TestBranchPreservesDraft(t *testing.T) {
	m := collaborationModel(t)
	draft := m.draft
	m.thread().proposal = "PRIVATE"
	tt := ui.NewTester(m.View, 1100, 820)
	tt.Frame()
	clickSave(t, tt, "转为任务")
	if !m.branchOpen || m.branchText != "private" {
		t.Fatal("branch not initialized")
	}
	m.branchText = "独立任务"
	tt.Frame()
	clickSave(t, tt, "核对任务")
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
	})
	if m.session.Task().Description != "独立任务" || m.draft != draft || m.session.Task().WorkgroupID != "" {
		t.Fatal("lost original draft")
	}
	m.BackToDraft()
	if !m.branchOpen || m.teamOpen || m.branchText != "独立任务" {
		t.Fatal("wrong redraft")
	}
}
func TestReuseAccessOnly(t *testing.T) {
	m := workspaceModel(t)
	m.NewProvider()
	m.editName = "new"
	m.editPrompt = "mine"
	m.editRole = "review"
	a := provider.ConfiguredAgent{ID: "source", Role: "author", ModelID: "alpha", ProviderID: "openai", Route: provider.Route{KeyEnv: "MY_KEY", Edit: true, MaxOutput: 8192, InputRate: 2}, SystemPrompt: "other"}
	m.reuseSource(a)
	cfg, e := m.editorConfig()
	if e != nil || cfg.Route.Edit || cfg.Route.MaxOutput != 8192 || cfg.Route.KeyEnv != "MY_KEY" || m.editRole != "review" || m.editPrompt != "mine" || m.editName != "new" {
		t.Fatal(cfg, e)
	}
	m.reuseSource(provider.ConfiguredAgent{ExecKind: "cli", ExecCLI: "codex", CLIArgs: "--flag", CLIModel: "one"})
	if m.cliArgs != "" || m.cliModel != "one" || m.editExecCLI != "codex" {
		t.Fatal("execution parameters copied")
	}
}

func TestQuickPalFromUI(t *testing.T) {
	m := collaborationModel(t)
	m.page = pageProvider
	m.NewProvider()
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "快速设置角色…", "架构规划")
	if m.editName != "架构规划" || m.editRole != "架构规划" {
		t.Fatal("role picker", m.editName, m.editRole)
	}
	clickSave(t, tt, "复用其他 Pal 的接入…", "1  实现工程师  ·  claude")
	if m.editExecKind != "cli" || m.editExecCLI != "claude" {
		t.Fatal("copy source")
	}
	clickSave(t, tt, "接入", "模型 API")
	tt.Frame()
	clickSave(t, tt, "Anthropic", "Ollama")
	if m.editProvider != "ollama" {
		t.Fatalf("source %s", m.editProvider)
	}
}

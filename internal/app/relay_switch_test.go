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

// Exercise the real provider request path, CLI adapter, task lifecycle and
// worktree publisher. No live credentials or external models are needed.
func TestRelaySwitch(t *testing.T) {
	for _, cliFirst := range []bool{true, false} {
		t.Run(fmt.Sprint("cliFirst=", cliFirst), func(t *testing.T) {
			m := collaborationModel(t)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				body := string(data)
				if strings.Contains(body, "PRIVATE") || !strings.Contains(body, "调整加法") {
					t.Error("bad task envelope", body)
				}
				switch calls.Add(1) {
				case 1:
					if !strings.Contains(body, "接力规划") {
						t.Error("unexpected planner")
					}
					io.WriteString(w, `{"choices":[{"message":{"content":"plan-ticket"}}]}`)
				case 2:
					if !strings.Contains(body, "plan-ticket") || !strings.Contains(body, "replace_text") {
						t.Error("lost plan or tool")
					}
					if !cliFirst {
						w.WriteHeader(429)
						io.WriteString(w, `{"error":{"code":"insufficient_quota","message":"PRIVATE"}}`)
						return
					}
					if !strings.Contains(body, "接力恢复") || !strings.Contains(body, "限流") || !strings.Contains(body, "a + b") {
						t.Error("bad restored context", body)
					}
					io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"a + b","new":"b + a"}}]}`)
				case 3:
					if !strings.Contains(body, "接力复核") || !strings.Contains(body, "b + a") || !strings.Contains(body, "plan-ticket") {
						t.Error("missing review context", body)
					}
					io.WriteString(w, `{"choices":[{"message":{"content":"review-ok"}}]}`)
				default:
					t.Error("unexpected request")
				}
			}))
			defer server.Close()
			script := `#!/bin/sh
case "$2" in *PRIVATE*) exit 90;; *plan-ticket*) :;; *) exit 91;; esac
case "$2" in
 *接力恢复*额度耗尽*)
 sed -i 's/a + b/b + a/' add.go
 echo '{"type":"result","result":"cli-ok"}';;
 *)
 echo PRIVATE > add.go
 echo '{"type":"result","is_error":true,"result":"rate_limit_error PRIVATE"}';;
esac
`
			if err := os.WriteFile(m.agents[0].BinaryPath, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			m.own[1] = provider.ConfiguredAgent{ID: "qa", DisplayName: "文件编辑", ProviderID: "anthropic", ModelID: "edit", Route: provider.Route{Base: server.URL, Protocol: provider.Messages, Edit: true}}
			m.own = append(m.own, provider.ConfiguredAgent{ID: "plan", DisplayName: "架构", ProviderID: "deepseek", ModelID: "plan", Route: provider.Route{Base: server.URL, Protocol: provider.Chat}})
			m.newWorkgroupName = "接力"
			m.newWorkgroupMembers = map[string]bool{"provider:dev": true, "provider:qa": true, "provider:plan": true}
			m.CreateWorkgroup()
			m.roomTask("调整加法")
			m.planner, m.reviewer = "provider:plan", "provider:plan"
			m.failover = true
			primary, backup, reason := "provider:dev", "provider:qa", "限流"
			if !cliFirst {
				primary, backup, reason = backup, primary, "额度耗尽"
			}
			m.steps[0].Member = primary
			m.steps[0].Scope = "add.go"
			m.planTeam()
			if m.teamError != "" {
				t.Fatal(m.teamError)
			}
			waitFor(t, func() bool {
				m.mu.Lock()
				defer m.mu.Unlock()
				return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
			})
			if calls.Load() != 0 || len(m.batch.Jobs[1].Backups) != 1 || m.batch.Jobs[1].Backups[0].Member != backup {
				t.Fatal("unconfirmed or incorrect switch")
			}
			m.ConfirmPlan()
			waitFor(t, func() bool {
				m.mu.Lock()
				defer m.mu.Unlock()
				s := m.taskRecords[0].Status
				return s == string(core.StateReviewing) || s == string(core.StateFailed)
			})
			rev := m.session.Review()
			if calls.Load() != 3 || rev == nil || len(rev.Files) != 1 || rev.TestStatus != core.TestPassed || !strings.Contains(rev.Answer, reason) || strings.Contains(rev.Answer, "PRIVATE") || m.parts[1].Member != backup {
				t.Fatalf("calls %d review %+v failure %+v", calls.Load(), rev, m.session.Failure())
			}
			if err := m.session.Revert(); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go"))
			if !strings.Contains(string(data), "a + b") {
				t.Fatal("revert failed")
			}
		})
	}
}

func TestRelayStageEditor(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "first\nsecond"
	tt := ui.NewTester(m.View, 1040, 780)
	tt.Frame()
	clickSave(t, tt, "自动接力", "编辑实现 01")
	m.steps[0].Scope = "add.go"
	clickSave(t, tt, "下移步骤")
	if m.steps[1].Scope != "add.go" || m.steps[1].Goal != "first" || !m.customized {
		t.Fatal("move lost edits")
	}
	clickSave(t, tt, "移除步骤", "添加实现步骤")
	if len(m.steps) != 2 || m.steps[0].Goal != "second" || m.steps[1].Goal != "" {
		t.Fatal("stage editor failed")
	}
	m.steps[1].Goal = "third"
	clickSave(t, tt, "自动切换", "只读规划", "只读复核")
	if !m.failover || !m.skipPlan || !m.skipReview {
		t.Fatal("settings ignored")
	}
	jobs, e := m.relayJobs()
	if e != nil || len(jobs) != 2 || len(jobs[0].After) > 0 || len(jobs[1].After) != 1 || jobs[1].After[0] != 0 || len(jobs[0].Backups) > 0 {
		t.Fatalf("bad graph or duplicated harness %+v %v", jobs, e)
	}
}

func TestReviewRoutesToOnlySelectedProvider(t *testing.T) {
	m := collaborationModel(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := string(raw)
		if !strings.Contains(body, "接力复核") || !strings.Contains(body, "+package tiny") || !strings.Contains(body, "api v1") || strings.Contains(body, "replace_text") || strings.Contains(body, "PRIVATE") {
			t.Error("invalid review context", body)
		}
		switch calls.Add(1) {
		case 1:
			if !strings.Contains(body, "first-model") {
				t.Error("wrong primary")
			}
			w.WriteHeader(503)
			io.WriteString(w, "PRIVATE")
		case 2:
			if !strings.Contains(body, "second-model") || !strings.Contains(body, "接力恢复") {
				t.Error("wrong backup")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"accepted"}}]}`)
		default:
			t.Error("unexpected provider")
		}
	}))
	defer server.Close()
	m.own = append(m.own,
		provider.ConfiguredAgent{ID: "first", DisplayName: "主审", ProviderID: "anthropic", ModelID: "first-model", Route: provider.Route{Base: server.URL, Protocol: provider.Messages}},
		provider.ConfiguredAgent{ID: "second", DisplayName: "候补", ProviderID: "openai", ModelID: "second-model", Route: provider.Route{Base: server.URL, Protocol: provider.Chat}})
	m.newWorkgroupName = "验证"
	m.newWorkgroupMembers = map[string]bool{"provider:dev": true, "provider:first": true, "provider:second": true}
	m.CreateWorkgroup()
	m.roomTask("实现接口")
	m.skipPlan, m.failover = true, true
	m.reviewer, m.reviewBackup = "provider:first", "provider:second"
	m.planTeam()
	if m.teamError != "" {
		t.Fatal(m.teamError)
	}
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(core.StatePlanned)
	})
	if len(m.batch.Jobs[1].Backups) != 1 || m.batch.Jobs[1].Backups[0].Member != m.reviewBackup {
		t.Fatal("pinned choice ignored")
	}
	m.ConfirmPlan()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		s := m.taskRecords[0].Status
		return s == string(core.StateReviewing) || s == string(core.StateFailed)
	})
	rev := m.session.Review()
	if rev == nil || calls.Load() != 2 || !strings.Contains(rev.Answer, "accepted") || !strings.Contains(rev.Answer, "调用失败") {
		t.Fatalf("bad delivery %+v %+v", rev, m.session.Failure())
	}
}

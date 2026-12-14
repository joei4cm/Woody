package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
	"woody/internal/discover"
	"woody/internal/provider"
)

// Two personalized members can share one local CLI without sharing a
// checkout, each other's system prompts or the coordinator's conversation.
func collaborationModel(t *testing.T) *Model {
	t.Helper()
	m := workspaceModel(t)
	bin := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
set -eu
case "$2" in *"PRIVATE_CHAT"*) exit 73;; esac
case "$2" in
 *"审查返修"*) printf 'followup' > followup.txt;;
 *"实现成员"*)
  test ! -f LOCAL_NOTES.txt
  printf 'package tiny\n' > implementation.go
  ;;
 *"验证成员"*)
  test -f implementation.go
  case "$2" in *"api v1"*) :;; *) exit 19;; esac
  printf 'package tiny\n' > coverage_test.go
  ;;
 *) exit 43;;
esac
printf '%s\n' '{"type":"assistant"}' '{"type":"result","result":"api v1"}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	m.agents = []discover.Agent{{ID: "claude", Name: "Claude Code", BinaryPath: bin, Status: discover.Ready}}
	m.own = []provider.ConfiguredAgent{
		{ID: "dev", DisplayName: "实现工程师", Role: "实现成员", ExecKind: "cli", ExecCLI: "claude"},
		{ID: "qa", DisplayName: "测试工程师", Role: "验证成员", ExecKind: "cli", ExecCLI: "claude"},
	}
	m.SelectAgent("provider:dev")
	m.newWorkgroupMembers = map[string]bool{"provider:dev": true, "provider:qa": true}
	m.newWorkgroupName = "支付服务组"
	m.CreateWorkgroup()
	m.thread().turns = []turn{{Question: "PRIVATE_CHAT", Answer: "private"}}
	m.draft = "实现支付状态查询接口\n补充状态迁移的边界测试"
	return m
}

func TestWorkgroupFromComposerToBoard(t *testing.T) {
	m := collaborationModel(t)
	tt := ui.NewTester(m.View, 1024, 720)
	click := func(names ...string) { t.Helper(); clickSave(t, tt, names...) }
	wait := func(st core.State) {
		t.Helper()
		waitFor(t, func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return len(m.taskRecords) > 0 && m.taskRecords[0].Status == string(st) || m.sessionState() == core.StateFailed
		})
		tt.Frame()
		if m.sessionState() != st {
			t.Fatalf("state %s: %+v", m.sessionState(), m.session.Failure())
		}
	}
	click("发送任务")
	if !m.teamOpen || len(m.jobs) != 2 || m.jobs[1].Member != "provider:qa" {
		t.Fatal("missing job assignments")
	}
	// Click the dependency option, not the numbered title of the first row.
	click("依赖 #1", "核对分工")
	wait(core.StatePlanned)
	if len(m.taskRecords[0].Parts) != 2 || m.taskRecords[0].Parts[1].Status != "waiting" {
		t.Fatal("board", m.taskRecords)
	}
	if _, err := os.Stat(filepath.Join(m.repoPath, "implementation.go")); !os.IsNotExist(err) {
		t.Fatal("wrote before confirmation")
	}
	click("确认并执行")
	wait(core.StateReviewing)
	r := m.session.Review()
	if len(r.Files) != 2 || r.TestStatus != core.TestPassed {
		t.Fatalf("%+v", r)
	}
	m.page = pageBoard
	tt.Frame()
	if !tt.HasText("已交接") || len(boardRows(m.projectTasks())) != 3 {
		t.Fatal("missing handoff")
	}
	m.page = pageDM
	tt.Frame()
	click("继续修改")
	m.feedback = "再核对接口"
	tt.Frame()
	click("核对修改", "确认并执行")
	wait(core.StateReviewing)
	if rev := m.session.Review(); rev.Round != 2 || len(rev.RoundFiles) != 1 || rev.RoundFiles[0] != "followup.txt" {
		t.Fatalf("wrong revision: %+v", rev)
	}
	click("撤销改动", "确认撤销")
	if m.sessionState() != core.StateReverted {
		t.Fatal(m.sessionState())
	}
	for _, name := range []string{"implementation.go", "coverage_test.go", "followup.txt"} {
		if _, err := os.Stat(filepath.Join(m.repoPath, name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	restarted := restartModel(t, m)
	rows := boardRows(restarted.projectTasks())
	if len(rows) != 3 || rows[1].Status != "reverted" || !strings.Contains(rows[2].Description, "依赖 #1") || rows[2].Note != "" {
		t.Fatal(rows)
	}
}

func TestPromptPreviewUsesEditedProfile(t *testing.T) {
	m := workspaceModel(t)
	m.page = pageProvider
	m.editRole = "测试负责人"
	m.editSpecialty = "数据库"
	m.editSkills = "Go"
	m.editPrompt = "给复现步骤"
	m.promptPreview = true
	tt := ui.NewTester(m.View, 1024, 720)
	for i, phase := range []string{"询问", "规划", "执行", "审查返修", "协作交接"} {
		clickSave(t, tt, phase)
		if m.previewMode != i {
			t.Fatal("wrong sample", phase)
		}
		for _, part := range []string{"测试负责人", "数据库", "Go", "给复现步骤"} {
			if !strings.Contains(m.promptSample(), part) {
				t.Fatalf("%s missing %s", phase, part)
			}
		}
	}
	clickSave(t, tt, "关闭")
	if m.promptPreview || m.compareOn.Running || m.compareOff.Running {
		t.Fatal("unexpected provider invocation")
	}
}

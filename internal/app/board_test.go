package app

import (
	"strings"
	"testing"

	"woody/internal/core"
	"woody/internal/workspace"
)

// Every task-record status the session can report lands in a kanban
// column; nothing a task can be left in disappears from the board.
func TestBoardColumnsMapAllTaskStatuses(t *testing.T) {
	statuses := []string{
		string(core.StateTaskDraft), string(core.StatePlanning), string(core.StatePlanned),
		string(core.StateRunning), string(core.StateReviewing), string(core.StateKept),
		string(core.StateReverted), string(core.StateCancelled), string(core.StateFailed),
	}
	for _, s := range statuses {
		if boardColumnOf(s) < 0 {
			t.Fatalf("status %q has no board column", s)
		}
	}
	if boardColumnOf("idle") >= 0 || boardColumnOf("repo-open") >= 0 {
		t.Fatal("non-task states must not appear on the board")
	}
}

func TestShortDate(t *testing.T) {
	if got := shortDate("2026-12-13T10:22:08+08:00"); got != "12-13 10:22" {
		t.Fatalf("shortDate = %q", got)
	}
	if got := shortDate("weird"); got != "weird" {
		t.Fatalf("shortDate passthrough = %q", got)
	}
}

// The registry stamps every record it writes, and old records without a
// stamp still load.
func TestRecordTaskStampsUpdatedAt(t *testing.T) {
	s, err := workspace.Open(t.TempDir() + "/workspace.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProject("payments-api", workspace.KindGitRepo, "/tmp/payments-api"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTask(workspace.TaskRecord{ID: "t1", ProjectID: "p1", Description: "登录校验", Status: "reviewing"}); err != nil {
		t.Fatal(err)
	}
	tasks := s.Tasks("p1")
	if len(tasks) != 1 {
		t.Fatalf("%+v", tasks)
	}
	if len(tasks[0].UpdatedAt) < 16 || !strings.HasPrefix(tasks[0].UpdatedAt, "20") {
		t.Fatalf("updated_at not stamped: %q", tasks[0].UpdatedAt)
	}
}

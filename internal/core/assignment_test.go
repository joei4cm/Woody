package core

import (
	"testing"

	"woody/internal/fakeagent"
)

// The assignment last set on the session lands on the next drafted task:
// project and workgroup ids, and an assignee that says workgroup or single
// member. An empty workgroup id means a direct-to-member dispatch.
func TestSetAssignmentCopiesIntoDraftedTask(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	s.SetAssignment("proj-1", "wg-9", Assignee{Kind: AssigneeWorkgroup, ID: "wg-9"})
	if err := s.DraftTask("login validation"); err != nil {
		t.Fatal(err)
	}
	task := s.Task()
	if task == nil {
		t.Fatal("no task")
	}
	if task.ProjectID != "proj-1" || task.WorkgroupID != "wg-9" {
		t.Fatalf("project %q workgroup %q", task.ProjectID, task.WorkgroupID)
	}
	if task.Assignee.Kind != AssigneeWorkgroup || task.Assignee.ID != "wg-9" {
		t.Fatalf("assignee %+v", task.Assignee)
	}

	// A direct dispatch: no workgroup, one member.
	s2 := New(fakeagent.New())
	if _, err := s2.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	s2.SetAssignment("proj-1", "", Assignee{Kind: AssigneeAgent, ID: "claude"})
	if err := s2.DraftTask("second"); err != nil {
		t.Fatal(err)
	}
	task2 := s2.Task()
	if task2.WorkgroupID != "" {
		t.Fatalf("direct dispatch kept workgroup %q", task2.WorkgroupID)
	}
	if task2.Assignee.Kind != AssigneeAgent || task2.Assignee.ID != "claude" {
		t.Fatalf("assignee %+v", task2.Assignee)
	}
	if task2.ProjectID != "proj-1" {
		t.Fatalf("project %q", task2.ProjectID)
	}
}

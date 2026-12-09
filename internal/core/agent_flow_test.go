package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"woody/internal/agent"
)

type scriptedAgent struct {
	steps  []agent.Step
	result agent.Result
	err    error
	write  func(repo string) error
}

func (a scriptedAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}

func (a scriptedAgent) Run(_ context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if a.write != nil {
		if err := a.write(req.Repo); err != nil {
			return agent.Result{}, err
		}
	}
	for _, step := range a.steps {
		emit(step)
	}
	return a.result, a.err
}

func TestRealAgentTestEventAndNoChanges(t *testing.T) {
	repo := prepare(t)
	code := 0
	worker := scriptedAgent{
		steps:  []agent.Step{{StepID: "edit", Status: "done"}, {StepID: "edit", Status: "done"}, {StepID: "go-test", Status: "done"}},
		result: agent.Result{TestCommand: "go test .", TestExit: &code},
	}
	s := New(worker)
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("make no edit"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	state, _ := s.State()
	if state != StateReviewing {
		t.Fatalf("state %s", state)
	}
	review := s.Review()
	if review == nil || len(review.Files) != 0 || review.TestStatus != TestPassed {
		t.Fatalf("review %+v", review)
	}
	if countEvent(s.Events(), "task.step_updated") != 2 {
		t.Fatalf("duplicate step events: %+v", s.Events())
	}
	finished := find(t, s.Events(), "test.finished")
	if finished.Data["status"] != string(TestPassed) || finished.Data["exit_code"].(int) != 0 {
		t.Fatalf("test event %+v", finished.Data)
	}
	if countEvent(s.Events(), "task.no_changes") != 1 {
		t.Fatal("missing no-changes event")
	}
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
}

func TestNoChangesRevertRestoresBaseline(t *testing.T) {
	repo := prepare(t)
	s := New(scriptedAgent{result: agent.Result{}})
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("nothing"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, "add.go")); err != nil {
		t.Fatal(err)
	}
}

func countEvent(events []Event, name string) int {
	n := 0
	for _, ev := range events {
		if ev.Name == name {
			n++
		}
	}
	return n
}

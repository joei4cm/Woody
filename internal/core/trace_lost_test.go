package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/agent"
)

// traceLostAgent writes a real file and reports the write trace lost
// mid-run, the shape a real CLI run lands in when strace dies under it.
type traceLostAgent struct {
	req agent.Request
}

func (a *traceLostAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}

func (a *traceLostAgent) SubprocessRun() bool { return true }

func (a *traceLostAgent) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	a.req = req
	if req.OnTraceLost != nil {
		req.OnTraceLost("strace ptrace error")
	}
	path := filepath.Join(req.Repo, "add.go")
	body, err := os.ReadFile(path)
	if err != nil {
		return agent.Result{}, err
	}
	if err := os.WriteFile(path, append(body, []byte("\nfunc Mul(a, b int) int { return a * b }\n")...), 0o644); err != nil {
		return agent.Result{}, err
	}
	emit(agent.Step{StepID: "edit", Status: "started"})
	emit(agent.Step{StepID: "edit", Status: "done"})
	return agent.Result{ExitCode: 0}, nil
}

// A run whose trace was lost must never end in a successful restore. The
// revert keeps every byte on disk, reports the conflict, and gates retry.
func TestTraceLostRevertGates(t *testing.T) {
	repo := prepare(t)
	s := New(&traceLostAgent{})
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	if err := s.DraftTask("add Mul"); err != nil {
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
		t.Fatalf("state after confirm=%s", state)
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	state2, _ := s.State()
	if state2 != StateFailed {
		t.Fatalf("state after revert=%s want failed", state2)
	}
	if !s.ConflictGate() {
		t.Fatal("conflict gate not set after a trace-lost revert")
	}
	body, _ := os.ReadFile(filepath.Join(repo, "add.go"))
	if !strings.Contains(string(body), "func Mul") {
		t.Fatal("agent bytes were removed from disk during a trace-lost revert")
	}
	sawReverted, sawFailed := false, false
	for _, ev := range s.Events() {
		if ev.Name == "changes.reverted" {
			sawReverted = true
		}
		if ev.Name == "task.failed" {
			if v, ok := ev.Data["restored"].(bool); ok && v {
				t.Fatal("task.failed reported restored=true under a lost trace")
			}
			if v, _ := ev.Data["reason"].(string); v != "trace-lost" && v != "conflict" {
				t.Fatalf("task.failed reason=%q", v)
			}
			sawFailed = true
		}
	}
	if sawReverted {
		t.Fatal("changes.reverted emitted under a lost trace")
	}
	if !sawFailed {
		t.Fatal("task.failed not emitted under a lost trace")
	}
}

package team

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"woody/internal/agent"
	"woody/internal/core"
)

type worker func(agent.Request) error

func (w worker) Plan(context.Context, agent.Request) ([]string, error) { return []string{"edit"}, nil }
func (w worker) Run(ctx context.Context, q agent.Request, _ func(agent.Step)) (agent.Result, error) {
	return agent.Result{AgentOutput: "handoff " + q.Description}, w(q)
}

func repo(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "source"), []byte("original\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = path
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	return path
}
func run(t *testing.T, path string, b *Batch) *core.Session {
	t.Helper()
	s := core.New(b)
	if _, err := s.OpenRepo(path); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.DraftTask("goal"); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfigureDraft(agent.Verification{Command: "test -f finished"}, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(ctx); err != nil {
		t.Fatalf("confirm: %v %+v", err, s.Failure())
	}
	return s
}
func TestParallelHandoffAndUndo(t *testing.T) {
	path := repo(t)
	ready := make(chan string, 2)
	release := make(chan struct{})
	go func() {
		a, b := <-ready, <-ready
		if a == b || a == path || b == path {
			t.Error("shared checkout")
		}
		close(release)
	}()
	work := worker(func(q agent.Request) error {
		if _, err := os.Stat(filepath.Join(q.Repo, ".git")); err != nil {
			return err
		}
		ready <- q.Repo
		select {
		case <-release:
		case <-time.After(3 * time.Second):
			return errors.New("jobs serialized")
		}
		return os.WriteFile(filepath.Join(q.Repo, q.Description), []byte("edited\n"), 0644)
	})
	finish := worker(func(q agent.Request) error {
		for _, name := range []string{"source", "other"} {
			data, _ := os.ReadFile(filepath.Join(q.Repo, name))
			if string(data) != "edited\n" || !strings.Contains(q.SystemPrompt, "handoff "+name) {
				return errors.New("missing dependency")
			}
		}
		return os.WriteFile(filepath.Join(q.Repo, "finished"), []byte("ok"), 0644)
	})
	b := &Batch{Jobs: []Job{
		{Member: "a", Name: "A", Goal: "source", Worker: work, Scope: "source"},
		{Member: "b", Name: "B", Goal: "other", Worker: work},
		{Member: "c", Name: "C", Goal: "check", Worker: finish, After: []int{0, 1}},
	}}
	s := run(t, path, b)
	if r := s.Review(); r == nil || len(r.Files) != 3 || r.TestStatus != core.TestPassed {
		t.Fatalf("review: %+v %+v", r, s.Failure())
	}
	if err := s.Revert(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(path, "source")); string(data) != "original\n" {
		t.Fatal("undo lost source", s.Failure())
	}
	for _, n := range []string{"other", "finished"} {
		if _, err := os.Stat(filepath.Join(path, n)); !os.IsNotExist(err) {
			t.Fatal("undo left", n)
		}
	}
}
func TestNoPublishOnUnsafeBatch(t *testing.T) {
	for _, test := range []string{"scope", "collision", "failure", "edit", "branch"} {
		t.Run(test, func(t *testing.T) {
			path := repo(t)
			job := worker(func(q agent.Request) error {
				if q.Description == "A" {
					if test == "failure" {
						return errors.New("stop")
					}
					if test == "branch" {
						cmd := exec.Command("git", "switch", "-c", "new-branch")
						cmd.Dir = path
						if err := cmd.Run(); err != nil {
							return err
						}
					}
					if test == "edit" {
						if err := os.WriteFile(filepath.Join(path, "source"), []byte("mine"), 0644); err != nil {
							return err
						}
					}
				}
				name := q.Description
				if test == "collision" {
					name = "source"
				}
				return os.WriteFile(filepath.Join(q.Repo, name), []byte(q.Description), 0644)
			})
			b := &Batch{Jobs: []Job{{Member: "a", Goal: "A", Worker: job}, {Member: "b", Goal: "B", Worker: job}}}
			if test == "scope" {
				b.Jobs[0].Scope = "src"
			}
			if test == "failure" {
				b.Jobs[1].After = []int{0}
				b.Jobs[1].Worker = worker(func(agent.Request) error { t.Error("ran blocked task"); return nil })
			}
			s := run(t, path, b)
			if s.Failure() == nil {
				t.Fatal("unsafe batch succeeded")
			}
			want := "original\n"
			if test == "edit" {
				want = "mine"
			}
			data, _ := os.ReadFile(filepath.Join(path, "source"))
			if string(data) != want {
				t.Fatal("clobbered local edits")
			}
			files, _ := os.ReadDir(path)
			if len(files) != 2 {
				t.Fatal("partial publish")
			}
		})
	}
}

func TestTransitiveHandoffAndFailedVerification(t *testing.T) {
	path := repo(t)
	w := worker(func(q agent.Request) error {
		if q.Description == "third" {
			for _, dep := range []string{"first", "second"} {
				if _, err := os.Stat(filepath.Join(q.Repo, dep)); err != nil || !strings.Contains(q.SystemPrompt, "handoff "+dep) {
					return errors.New("missing ancestor")
				}
			}
		}
		return os.WriteFile(filepath.Join(q.Repo, q.Description), []byte("ok"), 0644)
	})
	b := &Batch{Jobs: []Job{{Member: "dev", Goal: "first", Worker: w}, {Member: "dev", Goal: "second", After: []int{0}, Worker: w}, {Member: "qa", Goal: "third", After: []int{1}, Worker: w}}}
	s := run(t, path, b)
	if r := s.Review(); r == nil || r.TestStatus != core.TestFailed || len(r.Files) != 3 {
		t.Fatalf("expected review after failed test: %+v %+v", r, s.Failure())
	}
	b.Jobs[0].After = []int{2}
	if err := b.Validate(); err == nil {
		t.Fatal("accepted dependency cycle")
	}
}

type cancellable struct {
	worker
	started chan string
}

func (c cancellable) Run(ctx context.Context, q agent.Request, _ func(agent.Step)) (agent.Result, error) {
	c.started <- q.Repo
	<-ctx.Done()
	return agent.Result{}, ctx.Err()
}

func TestCancellationRemovesTrees(t *testing.T) {
	path := repo(t)
	started := make(chan string, 2)
	w := cancellable{worker: func(agent.Request) error { return nil }, started: started}
	b := &Batch{Jobs: []Job{{Member: "dev", Goal: "A", Worker: w}, {Member: "qa", Goal: "B", Worker: w}}}
	s := core.New(b)
	if _, err := s.OpenRepo(path); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.DraftTask("cancel"); err != nil {
		t.Fatal(err)
	}
	if err := s.Plan(ctx); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Confirm(ctx) }()
	var paths []string
	for range 2 {
		select {
		case path := <-started:
			paths = append(paths, path)
		case <-ctx.Done():
			t.Fatal("workers did not start")
		}
	}
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if state, _ := s.State(); state != core.StateCancelled {
		t.Fatal(state)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("worktree left behind", path)
		}
	}
}

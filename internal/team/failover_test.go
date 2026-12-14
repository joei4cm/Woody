package team

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"woody/internal/agent"
)

func TestReplaySuccessfulAncestorsOnly(t *testing.T) {
	var plans, failed, completed int
	var previous agent.Request
	path := repo(t)
	plan := worker(func(q agent.Request) error {
		plans++
		return os.WriteFile(filepath.Join(q.Repo, "source"), []byte("stable"), 0644)
	})
	partial := worker(func(q agent.Request) error {
		failed++
		previous = q
		if err := os.WriteFile(filepath.Join(q.Repo, "finished"), []byte("partial"), 0644); err != nil {
			return err
		}
		return agent.Quota.Wrap(errors.New("PRIVATE"))
	})
	backup := worker(func(q agent.Request) error {
		completed++
		if q.TaskID == previous.TaskID || q.RunID == previous.RunID || q.Repo == previous.Repo || !strings.Contains(q.SystemPrompt, "handoff plan") || !strings.Contains(q.SystemPrompt, "接力恢复") || strings.Contains(q.SystemPrompt, "PRIVATE") || len(q.Allowed) != 1 || q.Allowed[0] != "finished" {
			t.Errorf("bad handoff %+v", q)
		}
		b, _ := os.ReadFile(filepath.Join(q.Repo, "source"))
		if string(b) != "stable" {
			t.Error("ancestor lost")
		}
		f := filepath.Join(q.Repo, "finished")
		if b, _ := os.ReadFile(f); string(b) == "partial" {
			t.Error("failed edit leaked")
		}
		return os.WriteFile(f, []byte(q.Description), 0644)
	})
	step := Job{Member: "A", Name: "A", Source: "one", Goal: "edit", After: []int{0}, Scope: "finished", Worker: partial, Backups: []Candidate{{Member: "B", Name: "B", Source: "two", Worker: backup}}}
	last := step
	last.Goal = "finish"
	last.After = []int{1}
	b := &Batch{Relay: true, Jobs: []Job{{Member: "plan", Name: "plan", Goal: "plan", Worker: plan}, step, last}}
	s := run(t, path, b)
	review := s.Review()
	if review == nil || plans != 1 || failed != 1 || completed != 2 || !strings.Contains(review.Answer, "已跳过") || strings.Contains(review.Answer, "PRIVATE") {
		t.Fatalf("review %+v failure %+v %d/%d/%d", review, s.Failure(), plans, failed, completed)
	}
	data, _ := os.ReadFile(filepath.Join(path, "finished"))
	if string(data) != "finish" {
		t.Fatal("not delivered")
	}
}

func TestRelayStops(t *testing.T) {
	for _, reason := range []string{"scope", "local", "cancel", "exhausted"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			attempts := 0
			w := worker(func(q agent.Request) error {
				attempts++
				switch reason {
				case "scope":
					if err := os.WriteFile(filepath.Join(q.Repo, "outside"), nil, 0644); err != nil {
						return err
					}
				case "local":
					return errors.New("guard: HTTP 429")
				case "cancel":
					cancel()
				}
				return agent.Unavailable.Wrap(errors.New("PRIVATE"))
			})
			j := Job{Member: "A", Name: "A", Goal: "goal", Scope: "source", Worker: w, Source: "one", Backups: []Candidate{{Member: "B", Name: "B", Source: "two", Worker: w}, {Member: "C", Name: "C", Source: "three", Worker: w}}}
			_, err := runStage(ctx, agent.Request{}, 0, j, nil, nil, func(string) (string, error) { return repo(t), nil }, &sync.Map{}, func(string, string) {})
			want := 1
			if reason == "exhausted" {
				want = 3
			}
			if err == nil || strings.Contains(err.Error(), "PRIVATE") || attempts != want {
				t.Fatalf("attempts %d err %v", attempts, err)
			}
		})
	}
}

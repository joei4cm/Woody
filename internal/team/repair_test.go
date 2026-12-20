package team

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"woody/internal/agent"
	"woody/internal/core"
)

func TestReviewDirectedRepair(t *testing.T) {
	for _, mode := range []string{"one", "both", "escape", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			path := repo(t)
			calls := map[string]int{}
			w := worker(func(q agent.Request) error {
				name := q.Description
				text := "initial"
				if q.ReviewEvidence != "" {
					if !q.Disposable || q.Repo == path || len(q.Allowed) != 1 || q.Allowed[0] != name || !strings.Contains(q.ReviewEvidence, name) || strings.Contains(q.ReviewEvidence, "source") && strings.Contains(q.ReviewEvidence, "finished") {
						return errors.New("incorrect delegation")
					}
					calls[name]++
					if mode == "escape" {
						return os.WriteFile(filepath.Join(q.Repo, "other"), []byte("edit"), 0644)
					}
					data, _ := os.ReadFile(filepath.Join(q.Repo, name))
					if string(data) != "initial" {
						return errors.New("wrong base")
					}
					text = "fixed"
				}
				return os.WriteFile(filepath.Join(q.Repo, name), []byte(text), 0644)
			})
			b := &Batch{Jobs: []Job{{Member: "a", Goal: "source", Worker: w, Scope: "source"}, {Member: "b", Goal: "finished", Worker: w, Scope: "finished"}}}
			s := run(t, path, b)
			evidence := `[{"File":"source"}]`
			if mode == "both" {
				evidence = `[{"File":"source"},{"File":"finished"}]`
			}
			if mode == "unknown" {
				evidence = `[{"File":"other"}]`
			}
			err := s.RepairAt(t.Context(), s.Live().Phase, evidence, nil)
			read := func(name string) string { v, _ := os.ReadFile(filepath.Join(path, name)); return string(v) }
			if mode == "escape" || mode == "unknown" {
				if read("source") != "initial" || read("other") != "" || s.Review() == nil || s.Review().Round != 1 {
					t.Fatalf("unsafe publication %v %+v", err, s.Review())
				}
				return
			}
			if err != nil || s.Review() == nil || s.Review().Round != 2 || s.Review().TestStatus != core.TestPassed || read("source") != "fixed" || calls["source"] != 1 || (calls["finished"] == 1) != (mode == "both") {
				t.Fatalf("routing %v %+v %v %+v", err, s.Review(), calls, s.Failure())
			}
			if err := s.PreviousReview(); err != nil || read("source") != "initial" {
				t.Fatal("rollback", err)
			}
		})
	}
}

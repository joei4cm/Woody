package perf_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/baseline"
	"woody/internal/core"
	"woody/internal/fakeagent"
	"woody/internal/perf"
)

// TestBench prints the three headless measurements. It does not fail on a
// duration. Run it with `go test ./internal/perf -run TestBench -v`.
func TestBench(t *testing.T) {
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	perf.Reset()
	repo := prepare(t)

	perf.MarkStart("repo.open")
	s := core.New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	perf.MarkEnd("repo.open")

	if err := s.DraftTask("add Sub"); err != nil {
		t.Fatal(err)
	}
	perf.MarkStart("agent.first_progress")
	if err := s.Plan(context.Background()); err != nil {
		t.Fatal(err)
	}
	perf.MarkEnd("agent.first_progress")

	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	perf.MarkStart("diff.present")
	text, files, err := baseline.UnifiedDiff(repo, s.Baseline())
	if err != nil {
		t.Fatal(err)
	}
	perf.MarkEnd("diff.present")
	if text == "" || len(files) == 0 {
		t.Fatalf("empty diff")
	}

	byName := map[string]int64{}
	for _, m := range perf.Snapshot() {
		byName[m.Name] = m.ElapsedMs
	}
	fmt.Printf("repo.open %d ms\n", byName["repo.open"])
	fmt.Printf("diff.present %d ms\n", byName["diff.present"])
	fmt.Printf("agent.first_progress %d ms\n", byName["agent.first_progress"])
	fmt.Printf("window.interactive N/A (headless measurement; the window smoke is cmd/woody-ui)\n")
}

func prepare(t *testing.T) string {
	t.Helper()
	dest := t.TempDir()
	src := filepath.Join("..", "..", "testdata", "tiny")
	for _, name := range []string{"add.go", "add_test.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dest, name), data, 0o644)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dest
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Woody Fixture", "GIT_AUTHOR_EMAIL=woody-fixture@example.com", "GIT_COMMITTER_NAME=Woody Fixture", "GIT_COMMITTER_EMAIL=woody-fixture@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %s", strings.Join(args, " "), out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "fixture baseline")
	os.WriteFile(filepath.Join(dest, "LOCAL_NOTES.txt"), []byte("do-not-touch\n"), 0o644)
	return dest
}

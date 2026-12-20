package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"woody/internal/fakeagent"
)

func reviewedCandidate(t *testing.T) (*Session, string) {
	t.Helper()
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	repo := prepare(t)
	s := New(fakeagent.New())
	if _, err := s.OpenRepo(repo); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{s.DraftTask("add Sub"), s.Plan(t.Context()), s.Confirm(t.Context())} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if r := s.Review(); r == nil || len(r.Files) == 0 || s.ReviewDrift() {
		t.Fatal("invalid initial review")
	}
	return s, repo
}

func TestReviewProtectExternal(t *testing.T) {
	s, repo := reviewedCandidate(t)
	edit := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "add.go"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	edit("first")
	if !s.ReviewDrift() || !errors.Is(s.Keep(), ErrReviewChanged) || !s.Review().Stale {
		t.Fatal("stale acceptance")
	}
	edit("second")
	if !errors.Is(s.ProtectEdits(), ErrReviewChanged) {
		t.Fatal("stale protection request")
	}
	if err := s.ProtectEdits(); err != nil {
		t.Fatal(err)
	}
	if s.Review().Stale || s.Review().TestStatus != TestIdle || s.Task().Writeback.TestExitCode != nil {
		t.Fatal("stale verification survived")
	}
	if len(s.Review().Files) > 0 {
		if err := s.Revert(); err != nil {
			t.Fatal(err)
		}
	}
	if read(t, repo, "add.go") != "second" {
		t.Fatal("external edit overwritten")
	}
}
func TestReviewDuringRetest(t *testing.T) {
	s, repo := reviewedCandidate(t)
	err := s.RerunTests(func() {
		if err := os.WriteFile(filepath.Join(repo, "new-file.txt"), []byte("outside task"), 0644); err != nil {
			t.Fatal(err)
		}
	})
	if !errors.Is(err, ErrReviewChanged) || s.Review().TestStatus != TestIdle || !s.Review().Stale {
		t.Fatal("accepted verification after drift", err)
	}
}
func TestReviewCancelRetest(t *testing.T) {
	s, _ := reviewedCandidate(t)
	original := s.Review().Diff
	if err := s.RerunTests(func() {
		if err := s.StopRetest(); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if s.Review().TestStatus != TestIdle || s.Review().Diff != original || s.StopRetest() == nil {
		t.Fatal("cancel lost review")
	}
}

func TestTimelineBounded(t *testing.T) {
	s := New(fakeagent.New())
	for range 80 {
		s.observe("read_file", "started", "")
		s.observe("read_file", "done", "go.mod")
	}
	got := s.Activity()
	if len(got) != 64 || got[63].Detail != "go.mod" || got[63].Finished.IsZero() {
		t.Fatal("missing completed tool activity")
	}
	got[0].Name = "other"
	if s.Activity()[0].Name == "other" {
		t.Fatal("aliased activity")
	}
}

func TestRecheckBoundToApprovedPhase(t *testing.T) {
	s, _ := reviewedCandidate(t)
	phase := s.Live().Phase
	never := func() { t.Fatal("unauthorized retest started") }
	if !errors.Is(s.RerunTestsAt(t.Context(), "wrong", never), ErrState) {
		t.Fatal("stale phase")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(s.RerunTestsAt(ctx, phase, never), ErrState) || s.Live().Phase != phase {
		t.Fatal("cancelled request changed review")
	}
}

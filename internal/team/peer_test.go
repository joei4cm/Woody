package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/agent"
	"woody/internal/baseline"
)

func TestPeerBoundaries(t *testing.T) {
	path := repo(t)
	ctx := t.Context()
	base, e := Head(ctx, path)
	if e != nil {
		t.Fatal(e)
	}
	private := func(name string) bool { return strings.Contains(name, ".env") }
	write := func(name, text string) worker {
		return func(q agent.Request) error {
			if q.Repo == path || q.Allowed[0] != "source" || !q.Verification.Skip {
				t.Fatal("isolation")
			}
			return os.WriteFile(filepath.Join(q.Repo, name), []byte(text), 0600)
		}
	}
	for _, test := range []struct{ head, file, text string }{
		{strings.Repeat("0", 40), "source", "new"},
		{base, "out", "new"},
		{base, ".env", "secret"},
		{base, "source", "binary\x00ghp_abcdefghijklmnopqrstuvwxyz1234567890"},
		{base, "source", "ghp_abcdefghijklmnopqrstuvwxyz1234567890"},
		{base, "source", strings.Repeat("x", PeerLimit)},
	} {
		patch, err := ExecutePeer(ctx, path, test.head, "task", "source", "edit", write(test.file, test.text), private)
		if err == nil || patch != nil {
			t.Fatal("unsafe worker", test.file)
		}
	}
	patch, e := ExecutePeer(ctx, path, base, "task", "source", "edit", write("source", "new"), private)
	if e != nil {
		t.Fatal(e)
	}
	if got, _ := os.ReadFile(filepath.Join(path, "source")); string(got) != "original\n" {
		t.Fatal("primary changed")
	}
	// Receiver is also a disposable job checkout.
	if ReceivePeer(ctx, path, base, "other", patch, private) == nil {
		t.Fatal("escaped approved scope")
	}
}

func TestVerificationMustLeaveCandidateIntact(t *testing.T) {
	path := repo(t)
	b := &Batch{Relay: true, RequirePass: true, Jobs: []Job{{Member: "dev", Goal: "edit", Scope: "source", Worker: worker(func(q agent.Request) error {
		return os.WriteFile(filepath.Join(q.Repo, "source"), []byte("edited"), 0600)
	})}}}
	base, e := baseline.CaptureBaseline(path)
	if e != nil {
		t.Fatal(e)
	}
	q := agent.Request{Repo: path, BaselineID: base.ID, TaskID: "a", RunID: "a", Description: "edit", Verification: agent.Verification{Command: "git restore --source=HEAD --worktree source"}}
	if _, err := b.Run(t.Context(), q, nil); err == nil || !strings.Contains(err.Error(), "测试期间") || b.VerifiedTree != "" {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(path, "source")); string(got) != "original\n" {
		t.Fatal("candidate published")
	}
}

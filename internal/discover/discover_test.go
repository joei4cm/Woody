package discover

import (
	"context"
	"testing"
)

func TestDiscoverReportsKnownCLIs(t *testing.T) {
	got := Discover(context.Background())
	if len(got) != 13 {
		t.Fatalf("got %d agents", len(got))
	}
	want := []string{"claude", "codex", "agy", "pi", "grok", "antigravity", "codex-acp", "claude-agent-acp", "opencode", "kimi", "mcode", "code-acp", "gemini"}
	allowed := map[Status]bool{Missing: true, InstalledUnverified: true, NotLoggedIn: true, Ready: true}
	for i, a := range got {
		if a.ID != want[i] {
			t.Fatalf("agent %d is %s", i, a.ID)
		}
		if !allowed[a.Status] {
			t.Fatalf("%s has status %q", a.ID, a.Status)
		}
		if a.Status == Missing && a.BinaryPath != "" {
			t.Fatalf("%s is missing but has a path", a.ID)
		}
		if a.Status != Missing && a.BinaryPath == "" {
			t.Fatalf("%s is present but has no path", a.ID)
		}
		if a.Detection == "" {
			t.Fatalf("%s has no detection note", a.ID)
		}
	}
}

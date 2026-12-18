// Package discover probes the local agent CLIs Woody can hand a task to.
//
// A binary that is absent is missing. A probe that says the user is signed
// out is not_logged_in. A probe that says they are signed in is ready. A
// binary that is present but whose probe cannot tell is installed_unverified,
// which still allows a DM; a later auth failure carries that CLI's real
// login command.
package discover

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Status is the discovery result for one binary.
type Status string

const (
	Missing             Status = "missing"
	InstalledUnverified Status = "installed_unverified"
	NotLoggedIn         Status = "not_logged_in"
	Ready               Status = "ready"
)

// Agent is one discovered CLI.
type Agent struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	BinaryPath string `json:"binary_path"`
	Version    string `json:"version"`
	Status     Status `json:"status"`
	Detection  string `json:"detection"`
	LoginHint  string `json:"login_hint"`
}

// Known is the set Woody looks for, in a stable order.
func Known() []Agent {
	return []Agent{
		{ID: "claude", Name: "Claude Code"},
		{ID: "codex", Name: "Codex"},
		{ID: "agy", Name: "Antigravity"},
		{ID: "pi", Name: "Pi"},
		{ID: "grok", Name: "Grok Build · ACP"},
		{ID: "antigravity", Name: "Antigravity · ACP"},
		{ID: "codex-acp", Name: "Codex · ACP"},
		{ID: "claude-agent-acp", Name: "Claude Code · ACP"},
		{ID: "opencode", Name: "OpenCode"},
		{ID: "kimi", Name: "Kimi Code"},
		{ID: "mcode", Name: "MiniMax Code"},
		{ID: "code-acp", Name: "MiniMax Code · ACP"},
		{ID: "gemini", Name: "Gemini CLI"},
	}
}

// Discover probes every known CLI. Each probe is capped at two seconds.
func Discover(ctx context.Context) []Agent {
	out := Known()
	var wg sync.WaitGroup
	for i := range out {
		wg.Go(func() { out[i] = probe(ctx, out[i]) })
	}
	wg.Wait()
	return out
}

func probe(ctx context.Context, a Agent) Agent {
	path, err := exec.LookPath(a.ID)
	if err != nil {
		a.Status = Missing
		a.Detection = "binary not found on PATH"
		return a
	}
	a.BinaryPath = path
	a.Version = firstLine(run(ctx, path, "--version"))
	switch a.ID {
	case "claude":
		a.LoginHint = "claude auth login"
		return claudeStatus(ctx, a, path)
	case "codex":
		a.LoginHint = "codex login"
		return codexStatus(ctx, a, path)
	case "pi":
		a.LoginHint = "pi auth login <provider>"
		return piStatus(ctx, a, path)
	default:
		a.Status = InstalledUnverified
		a.Detection = "binary present; this CLI has no login-status command, so the sign-in state was not checked"
		a.LoginHint = a.ID + " (sign in with the CLI's own command)"
		return a
	}
}

func claudeStatus(ctx context.Context, a Agent, path string) Agent {
	out, err := runErr(ctx, path, "auth", "status")
	if err != nil {
		a.Status = InstalledUnverified
		a.Detection = "claude auth status failed: " + err.Error()
		return a
	}
	var body struct {
		LoggedIn bool `json:"loggedIn"`
	}
	if json.Unmarshal([]byte(out), &body) != nil {
		a.Status = InstalledUnverified
		a.Detection = "claude auth status did not return readable JSON"
		return a
	}
	if body.LoggedIn {
		a.Status = Ready
		a.Detection = "claude auth status reported loggedIn"
		return a
	}
	a.Status = NotLoggedIn
	a.Detection = "claude auth status reported loggedIn false"
	return a
}

func codexStatus(ctx context.Context, a Agent, path string) Agent {
	out, err := runErr(ctx, path, "login", "status")
	if err != nil {
		a.Status = InstalledUnverified
		a.Detection = "codex login status failed: " + err.Error()
		return a
	}
	line := strings.ToLower(firstLine(out))
	switch {
	case strings.Contains(line, "logged in"):
		a.Status = Ready
		a.Detection = "codex login status reported a signed-in account"
	case strings.Contains(line, "not logged") || strings.Contains(line, "logged out"):
		a.Status = NotLoggedIn
		a.Detection = "codex login status reported signed out"
	default:
		a.Status = InstalledUnverified
		a.Detection = "codex login status output was not recognized"
	}
	return a
}

func piStatus(ctx context.Context, a Agent, path string) Agent {
	out, err := runErr(ctx, path, "auth", "check", "--provider", "anthropic", "--json", "--no-refresh")
	if err != nil && strings.TrimSpace(out) == "" {
		a.Status = InstalledUnverified
		a.Detection = "pi auth check failed: " + err.Error()
		return a
	}
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "ready") && !strings.Contains(lower, "not_ready"):
		a.Status = Ready
		a.Detection = "pi auth check reported ready for the anthropic provider"
	case strings.Contains(lower, "not_ready"):
		a.Status = NotLoggedIn
		a.Detection = "pi auth check reported not_ready for the anthropic provider"
	default:
		a.Status = InstalledUnverified
		a.Detection = "pi auth check did not say ready or not_ready"
	}
	return a
}

func run(ctx context.Context, name string, args ...string) string {
	out, _ := runErr(ctx, name, args...)
	return out
}

func runErr(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// ACP returns the fixed stdio command suffix for a registered adapter.
// Neither a project nor a paired device can supply an executable or arguments.
func ACP(id string) ([]string, bool) {
	switch id {
	case "opencode", "kimi", "mcode", "code-acp":
		return []string{"acp"}, true
	case "gemini":
		return []string{"--acp"}, true
	case "grok":
		return []string{"agent", "stdio"}, true
	case "antigravity":
		return []string{"acp", "--process-per-session"}, true
	case "codex-acp", "claude-agent-acp":
		return nil, true
	}
	return nil, false
}
func Readable(id string) bool {
	_, acp := ACP(id)
	return acp || id == "codex" || id == "claude" || id == "pi"
}

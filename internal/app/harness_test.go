package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
	"woody/internal/agent"
	"woody/internal/discover"
	"woody/internal/provider"
	"woody/internal/runner"
)

func TestPermissionHostDecision(t *testing.T) {
	m := workspaceModel(t)
	tt := ui.NewTester(m.View, 1030, 710)
	tt.Frame()
	for _, choice := range []string{"拒绝", "仅允许一次", ""} {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan bool, 1)
		go func() {
			done <- m.askPermission(ctx, runner.Permission{Task: "task", Repo: "project", Kind: "edit", Title: "file"})
		}()
		for start := time.Now(); ; {
			m.mu.Lock()
			ready := len(m.permissions) == 1
			m.mu.Unlock()
			if ready {
				break
			}
			if time.Since(start) > 2*time.Second {
				cancel()
				t.Fatal("not queued")
			}
			time.Sleep(time.Millisecond)
		}
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		if choice == "" {
			cancel()
		} else {
			clickSave(t, tt, choice)
		}
		select {
		case ok := <-done:
			if ok != (choice == "仅允许一次") {
				t.Error(choice, ok)
			}
		case <-time.After(2 * time.Second):
			t.Error("no response")
		}
		cancel()
		tt.Frame()
	}
}

func TestHarnessAddDetected(t *testing.T) {
	m := workspaceModel(t)
	m.agents = []discover.Agent{{ID: "opencode", Name: "OpenCode", Status: discover.InstalledUnverified, BinaryPath: "/bin/true"}}
	before := len(m.own)
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	clickSave(t, tt, "添加为成员 · OpenCode")
	if len(m.own) != before || m.editExecCLI != "opencode" || m.cliPath != "/bin/true" || m.approval != "" || m.editName != "OpenCode" {
		t.Fatal(m.editName, m.cliPath, m.editExecCLI, m.approval)
	}
	m.approval = "scope"
	cfg, e := m.editorConfig()
	if e != nil || cfg.Approval != "scope" {
		t.Fatal(e, cfg)
	}
	m.reuseSource(cfg)
	if m.approval != "" {
		t.Error("reused automatic approvals")
	}
}

func TestHerdrProposals(t *testing.T) {
	m := workspaceModel(t)
	dir := t.TempDir()
	repo := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for file, script := range map[string]string{
		"herdr": `case "$1 $2" in
 "workspace create") echo '{"result":{"root_pane":{"pane_id":"w1:p2"}}}';;
 "pane run") sh -c "$4";;
 "pane close") exit 0;;
 *) exit 5;;
 esac`,
		"pi": `case "$*" in *--no-tools*) cat >/dev/null;printf '%s' "$PROPOSAL";; *) exit 2;;esac`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	m.own = []provider.ConfiguredAgent{{ID: "pane", ExecKind: "cli", ExecCLI: "pi", CLIPath: filepath.Join(dir, "pi"), Transport: "herdr"}}
	w, _ := m.workerFor("provider:pane")
	if w == nil {
		t.Fatal("no worker")
	}
	req := agent.Request{Repo: repo, Allowed: []string{"a.txt"}}
	req.Verification.Skip = true
	for _, path := range []string{"unauthorized", "a.txt"} {
		t.Setenv("PROPOSAL", `{"summary":"proposal","edits":[{"path":"`+path+`","old":"old","new":"changed"}]}`)
		_, e := w.Run(t.Context(), req, nil)
		b, _ := os.ReadFile(filepath.Join(repo, "a.txt"))
		if path == "a.txt" && (e != nil || string(b) != "changed") || path != "a.txt" && (e == nil || string(b) != "old") {
			t.Fatal(e, string(b))
		}
	}
}

package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/core"
	"woody/internal/fakeagent"
)

func TestADECheck(t *testing.T) {
	t.Setenv("WOODY_WORKSPACE", filepath.Join(t.TempDir(), "workspace.json"))
	t.Setenv("WOODY_FAKE_AGENT", "happy")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run := func(s *core.Session, desc string) {
		must(s.DraftTask(desc))
		must(s.Plan(context.Background()))
		must(s.Confirm(context.Background()))
		if s.Review() == nil {
			t.Fatalf("no review: %+v", s.Failure())
		}
		t.Logf("%s: diff files=%v", desc, s.Review().Files)
	}
	s := core.New(fakeagent.New())
	tiny := fixture(t)
	_, err := s.OpenRepo(tiny)
	must(err)
	run(s, "first")
	must(s.Keep())
	readCode := func() string {
		a, e := os.ReadFile(filepath.Join(tiny, "add.go"))
		must(e)
		b, e := os.ReadFile(filepath.Join(tiny, "add_test.go"))
		must(e)
		return string(a) + string(b)
	}
	firstCode := readCode()
	run(s, "repeat same task; no edits expected")
	t.Logf("second run bytes unchanged=%t", firstCode == readCode())
	if firstCode == readCode() && len(s.Review().Files) > 0 {
		t.Error("previously kept changes reappear in an unchanged task")
	}
	root := fixture(t)
	path := filepath.Join(t.TempDir(), "mockcli")
	must(os.WriteFile(path, []byte("#!/bin/sh\nprintf 'package tiny\\n' > added.go\n"), 0700))
	cli := core.New(&cliAgent{bin: path})
	_, err = cli.OpenRepo(root)
	must(err)
	must(cli.DraftTask("generic cli"))
	must(cli.Plan(context.Background()))
	must(cli.Confirm(context.Background()))
	if failed := cli.Failure(); failed != nil && strings.Contains(failed.TechnicalDetail, "strace") {
		if _, err := os.Stat(filepath.Join(root, "added.go")); !os.IsNotExist(err) {
			t.Fatal("untraced command wrote file")
		}
	} else {
		if _, err = os.Stat(filepath.Join(root, "added.go")); err != nil {
			t.Fatal(err)
		}
		must(cli.Revert())
		_, err = os.Stat(filepath.Join(root, "added.go"))
		state, _ := cli.State()
		t.Logf("generic CLI after undo: state=%s file still there=%t", state, err == nil)
		if !os.IsNotExist(err) || state != core.StateReverted {
			t.Error("CLI undo reports success with the generated file still present")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"content":[{"text":"Sample answer"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "offline-test")
	root = fixture(t)
	p := core.New(&providerAgent{})
	_, err = p.OpenRepo(root)
	must(err)
	run(p, "provider")
	if rev := p.Review(); rev.Answer != "Sample answer" || len(rev.Files) != 0 {
		t.Fatalf("text response polluted review: %+v", rev)
	}
	if _, err = os.Stat(filepath.Join(root, "WOODY_PROVIDER_REPLY.txt")); !os.IsNotExist(err) {
		t.Fatal("unexpected provider file")
	}
	m := NewModel(t.TempDir() + "/providers.json")
	m.SetFixture(true)
	m.OpenRepo(fixture(t))
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.opening })
	if m.currentProjectID == "" {
		t.Fatal("project not registered")
	}
	m.draft = "first draft"
	m.SubmitDraft()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return len(m.taskRecords) > 0 })
	m.BackToDraft()
	t.Logf("after editing: session=%s task id=%q board=%s", m.sessionState(), m.session.Task().ID, m.taskRecords[0].Status)
	m.draft = "revised draft"
	m.SubmitDraft()
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, r := range m.taskRecords {
			if r.Description == "revised draft" && r.Status == "planned" {
				return true
			}
		}
		return false
	})
	active := 0
	for _, task := range m.taskRecords {
		if task.Status == "planned" {
			active++
		}
		t.Logf("board after resubmitting %q: %s", task.Description, task.Status)
	}
	if active != 1 {
		t.Errorf("have %d planned items for one revised task", active)
	}
}

func TestProviderProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "private draft") {
			t.Error("connection probe sent draft")
		}
		io.WriteString(w, `{"content":[{"text":"OK"}]}`)
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "test-only")
	m := NewModel(t.TempDir() + "/providers.json")
	m.draft = "private draft"
	m.editModel = "example"
	m.checkConnection()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return !m.checking })
	if !m.checkOK || m.checkedSource != m.connectionKey() {
		t.Fatal(m.checkResult)
	}
	m.editModel = "other"
	if m.checkedSource == m.connectionKey() {
		t.Fatal("stale success")
	}
}

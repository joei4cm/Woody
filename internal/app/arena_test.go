package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/testui"
)

// Default CI exercises the host protocol and the Docker CLI boundary without
// installing a daemon. WOODY_TEST_IMAGE opts into the real offline verifier.
func arenaDocker(t *testing.T) string {
	t.Helper()
	if image := os.Getenv("WOODY_TEST_IMAGE"); image != "" {
		return image
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX Docker stub")
	}
	temp := t.TempDir()
	script := `#!/bin/sh
set -eu
id=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
if [ "$1" = context ]; then echo unix:///tmp/dummy.sock; exit 0; fi
shift 4
case "$1" in
image) echo "sha256:$id linux 0";;
create) echo "$id";;
start)
 d="$(mktemp -d)"
 trap 'rm -rf "$d"' EXIT
 tar -xf - -C "$d"
 test -s "$d/add_test.go" && test ! -e "$d/.env" || exit 11
 if grep -Fq 'return a + b' "$d/add.go"; then
  echo '{"Action":"pass","Test":"TestAdd","Package":"tiny"}'
  echo '{"Action":"pass","Package":"tiny"}'
 else
  echo '{"Action":"fail","Test":"TestAdd","Package":"tiny"}'
  echo '{"Action":"fail","Package":"tiny"}'
  exit 1
 fi;;
rm) ;;
*) exit 7;;
esac
`
	if os.Getenv("WOODY_STUB_DRIVERS") == "yes" {
		script = strings.Replace(script, "image) echo", `image) case "$5" in woody-arena:*) echo "sha256:$id linux 0 [\"$5\"]";exit 0;;esac; echo`, 1)
		driverID := strings.Repeat("a", 64)
		script = strings.Replace(script, "create) echo", `create) case "$*" in *python3*) echo `+driverID+`;exit 0;;esac; echo`, 1)
		script = strings.Replace(script, "start)", `start)
 if [ "$4" = "`+driverID+`" ]; then
 exec python3 -c 'import json
req=json.loads(input())
assert req["harness"] in ("codex","claude","opencode")
print(json.dumps(dict(prompt=req["prompt"],system="You are an offline worker.")),flush=True)
print(json.dumps(dict(result=json.loads(input())["text"])),flush=True)'
 fi`, 1)
	}
	// Docker client receives no PATH in its environment.
	if err := os.WriteFile(filepath.Join(temp, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", temp+string(os.PathListSeparator)+os.Getenv("PATH"))
	return "woody-go:fixture"
}

func arenaFixture(t *testing.T) (*Model, link.Client, string, *atomic.Int32) {
	t.Helper()
	m := workspaceModel(t)
	m.SelectAgent("fake")
	img := arenaDocker(t)
	if err := os.WriteFile(filepath.Join(m.repoPath, ".env"), []byte("do-not-share"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte("package tiny\nfunc Add(a,b int) int {return a - b}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		n := calls.Add(1)
		old, next := "a - b", "a * b"
		if n == 2 {
			old, next = "a * b", "a + b"
		}
		if !bytes.Contains(b, []byte(old)) || !bytes.Contains(b, []byte("repair Add")) || bytes.Contains(b, []byte("do-not")) || bytes.Contains(b, []byte("TestAdd")) || bytes.Contains(b, []byte(`"tools":`)) || bytes.Contains(b, []byte("NO_SHARE")) {
			t.Error("invalid model input")
		}
		payload, _ := json.Marshal(fmt.Sprintf(`{"edits":[{"path":"add.go","old":%q,"new":%q}]}`, old, next))
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}],"usage":{"prompt_tokens":1000,"completion_tokens":100,"total_tokens":1100}}`, payload)
	}))
	t.Cleanup(server.Close)
	a := provider.ConfiguredAgent{ID: "kai", DisplayName: "Kai", ModelID: "worker", SystemPrompt: "NO_SHARE", ProviderID: "openai", Route: provider.Route{Protocol: provider.Chat, Base: server.URL, InputRate: 1, OutputRate: 2, Edit: true}}
	other := a
	other.ID = "other"
	other.Route.InputRate = 12
	other.ModelID = "higher-cost"
	unknown := a
	unknown.ID = "unpriced"
	unknown.Route.InputRate = 0
	m.own = []provider.ConfiguredAgent{other, unknown, a}
	c := grantWork(t, m, true)
	operate(t, c, link.Operation{Kind: "send", Mode: "execute", Text: "repair Add"})
	waitFor(t, func() bool { return m.sessionState() == core.StatePlanned })
	return m, c, img, calls
}
func waitArena(t *testing.T, c link.Client) *arena.View {
	t.Helper()
	until := time.Now().Add(6 * time.Minute)
	for time.Now().Before(until) {
		w := fetchWork(t, c).Work.Arena
		if w == nil {
			t.Fatal("lost arena")
		}
		if !w.Busy && (w.Run == nil || w.Run.Record.State != "running") {
			return w
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("arena did not finish")
	return nil
}

func TestEngineeringRepair(t *testing.T) {
	m, c, img, calls := arenaFixture(t)
	ro := grantWork(t, m, false)
	v := fetchWork(t, c).Work
	if v.Arena == nil || !v.Arena.Ready || len(v.Arena.Members) != 2*(len(v.Arena.Harnesses)+1) {
		t.Fatalf("bad projection %+v", v.Arena)
	}
	a := arena.Action{Token: v.Arena.Token, Kind: "preview", Harness: "api", Files: []string{"add.go"}, Mode: "economy", Image: img, Strategy: "repair"}
	cmd := link.Command{Op: &link.Operation{Revision: v.Revision, Kind: "arena", Arena: &a, Confirmed: true}}
	if c.Send(t.Context(), cmd) == nil {
		t.Fatal("missing ticket")
	}
	cmd.Ticket = &link.WriteTicket{Sequence: 1, ID: rand.Text()}
	if ro.Send(t.Context(), cmd) == nil {
		t.Fatal("read only device ran preview")
	}
	if err := c.Send(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	w := waitArena(t, c)
	if w.Preview == nil || !strings.Contains(w.Preview.Name, "Kai") || w.UsedCalls != 0 || calls.Load() != 0 {
		t.Fatalf("unexpected preview %+v", w)
	}
	tt := ui.NewTester(m.View, 1180, 800)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	shot := func(name string) {
		for range 3 {
			tt.Frame()
		}
		testui.Capture(t, tt, name)
	}
	shot("woody-engineering-preview")
	m.mu.Lock()
	err := m.arenaAction(a, nil)
	m.mu.Unlock()
	if err == nil {
		t.Fatal("stale preview succeeded")
	}
	run := arena.Action{Token: w.Token, Kind: "run"}
	launch := link.Command{Op: &link.Operation{Kind: "arena", Arena: &run, Revision: fetchWork(t, c).Work.Revision, Confirmed: true}, Ticket: &link.WriteTicket{Sequence: 2, ID: rand.Text()}}
	if err = c.Send(t.Context(), launch); err != nil {
		t.Fatal(err)
	}
	_ = c.Send(t.Context(), launch)
	w = waitArena(t, c)
	if w.Run == nil || w.Run.Record.State != "passed" || w.Run.Before != "0/1" || w.Run.After != "1/1" || w.UsedCalls != 2 || calls.Load() != 2 || w.Run.Record.Cost != 2400 || w.Run.Record.Repairs != 1 {
		t.Fatalf("run %+v calls=%d %s", w.Run, calls.Load(), w.Problem)
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !strings.Contains(string(b), "return a - b") {
		t.Fatal("host edited before approval")
	}
	shot("woody-engineering-result")
	m.mu.Lock()
	err = m.arenaAction(arena.Action{Kind: "apply", Token: w.Token}, nil)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing || m.sessionState() == core.StateFailed })
	m.mu.Lock()
	defer m.mu.Unlock()
	live := m.session.Live()
	if live.Review == nil || live.Review.TestStatus != core.TestPassed || live.Task.Author().ID != "kai" || live.Task.AgentRef.ID != "fake" || !strings.Contains(live.Review.Diff, "return a + b") || !strings.HasPrefix(live.Review.TestCommand, "Docker") {
		t.Fatalf("bad review %+v %+v", live.Review, m.session.Failure())
	}
	saved, err := m.safeReview()
	if err != nil {
		t.Fatal(err)
	}
	worker, ref := m.workerFor("fake")
	recovered := core.New(worker)
	recovered.SetAgent(worker, ref)
	if _, err = recovered.OpenRepo(m.repoPath); err != nil {
		t.Fatal(err)
	}
	if err = recovered.ResumeReview(*saved, live.Task.ProjectID, live.Verification); err != nil {
		t.Fatal(err)
	}
	if recovered.Task().Author().ID != "kai" || recovered.Task().Writer().ID != "provider:kai" {
		t.Fatal("wrong trial attribution")
	}
	if err = recovered.Revise("follow up"); err != nil || recovered.Task().Author().ID != "fake" {
		t.Fatalf("trial escaped into next revision: %v", err)
	}
	m.Revert()
	b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go"))
	if live, _ := m.session.State(); live != core.StateReverted || !strings.Contains(string(b), "return a - b") {
		t.Fatalf("revert failed %s %s", live, b)
	}
}

func TestEngineeringBoundaries(t *testing.T) {
	refs := []core.ContextRef{{Kind: "scope", ID: "lib/"}}
	if !arenaSource("lib/calc.go", "go", refs) {
		t.Fatal("scope lost")
	}
	for _, path := range []string{"calc.go", "lib/../calc.go", "lib/.env", "lib/auth_test.go", "lib/tests/x.go", "lib/testdata/x.go", "lib/.config/x.go", "lib/vendor/x.go", "lib/calc.py", "lib/s\nx.go"} {
		if arenaSource(path, "go", refs) {
			t.Error(path)
		}
	}
	for _, path := range []string{"testcases.py", "conftest.py", "tests/calc.py", "setup.py", "test_add.py"} {
		if arenaSource(path, "python", nil) {
			t.Error(path)
		}
	}
	for _, path := range []string{"test-add.js", "hello.spec.tsx", "hello.test.js", "jest.config.js", "__tests__/a.ts", "node_modules/main.js"} {
		if arenaSource(path, "node", nil) {
			t.Error(path)
		}
	}
	src := map[string]string{"lib/x.go": "abc abc xyz"}
	for _, reply := range []string{
		`{"edits":[{"path":"lib/x_test.go","old":"xyz","new":"p"}]}`,
		`{"edits":[{"path":"lib/../lib/x.go","old":"xyz","new":"p"}]}`,
		`{"edits":[{"path":"lib/x.go","old":"xyz","new":"p"}],"shell":"test"}`,
		`{"edits":[{"path":"lib/x.go","old":"abc","new":"p"}]}`,
		`{"edits":[{"path":"lib/x.go","old":"xyz","new":"p"},{"path":"lib/x.go","old":"xy","new":"p"}]}`,
		`{"edits":[{"path":"lib/x.go","old":"xyz","new":"p"}]}{}`,
	} {
		if _, err := arenaEdits(reply, src); err == nil {
			t.Error("accepted", reply)
		}
	}
	if n, est := trialCost(provider.Usage{}, 2300); n != 2300 || !est {
		t.Fatal("unknown usage marked free")
	}
	if n, est := trialCost(provider.Usage{Input: 1, Output: 1, Cost: 4, Priced: true, Reported: true}, 2300); n <= 2300 || est {
		t.Fatal("overrun not detected")
	}
}

func TestEngineeringStale(t *testing.T) {
	t.Setenv("WOODY_TEST_IMAGE", "")
	m, c, img, calls := arenaFixture(t)
	act := func(a arena.Action) error { m.mu.Lock(); defer m.mu.Unlock(); return m.arenaAction(a, nil) }
	w := fetchWork(t, c).Work.Arena
	a := arena.Action{Kind: "preview", Token: w.Token, Image: img, Mode: "economy", Files: []string{"add_test.go"}}
	if err := act(a); err != nil {
		t.Fatal(err)
	}
	w = waitArena(t, c)
	if w.Preview != nil || w.Problem != badArenaFiles {
		t.Fatal("test selected")
	}
	a.Token = w.Token
	a.Files = []string{"add.go"}
	if err := act(a); err != nil {
		t.Fatal(err)
	}
	w = waitArena(t, c)
	if w.Preview == nil || w.Preview.Choice.Route.Strategy != "direct" || fetchWork(t, c).CanConfirm {
		t.Fatal("conflicting admission")
	}
	m.mu.Lock()
	m.own[2].ModelID = "changed"
	m.mu.Unlock()
	run := arena.Action{Token: w.Token, Kind: "run"}
	if act(run) == nil || fetchWork(t, c).Work.Arena.Ready {
		t.Fatal("switched model")
	}
	m.mu.Lock()
	m.own[2].ModelID = "worker"
	m.mu.Unlock()
	file := filepath.Join(m.repoPath, "add.go")
	if err := os.WriteFile(file, []byte("pending changes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := act(run); err != nil {
		t.Fatal(err)
	}
	w = waitArena(t, c)
	if w.Ready || w.Problem == "" || calls.Load() != 0 || w.UsedCalls != 0 {
		t.Fatal("stale checkout charged")
	}
}

func TestEngineeringRevoked(t *testing.T) {
	t.Setenv("WOODY_TEST_IMAGE", "")
	m, c, img, calls := arenaFixture(t)
	w := fetchWork(t, c).Work.Arena
	m.mu.Lock()
	d := m.sharing.host.Devices()[0]
	err := m.arenaAction(arena.Action{Kind: "preview", Token: w.Token, Image: img, Mode: "balanced", Files: []string{"add.go"}}, d)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	w = waitArena(t, c)
	m.mu.Lock()
	// Revoke after the durable debit, before the first model call.
	if w.Preview == nil {
		m.mu.Unlock()
		t.Fatal("no preview")
	}
	err = m.runArena(m.sandbox, d)
	if err == nil {
		err = m.sharing.host.Revoke(d)
	}
	locked := m.arenaLocked()
	dir, e := m.privateRoot("engineering", false)
	project := m.practice.root
	m.mu.Unlock()
	if err != nil || locked || e != nil {
		t.Fatal(err, locked, e)
	}
	defer dir.Close()
	waitFor(t, func() bool {
		l, e := arena.Load(dir, project)
		if e != nil || len(l.Records) != 1 || l.Records[0].State != "cancelled" {
			return false
		}
		used, cost := l.Used(time.Now())
		return used == 1 && cost > 0
	})
	if calls.Load() != 0 {
		t.Fatal("launched after revoke")
	}
}

func TestEngineeringChangedBeforeApply(t *testing.T) {
	t.Setenv("WOODY_TEST_IMAGE", "")
	m, c, img, calls := arenaFixture(t)
	send := func(a arena.Action) *arena.View {
		a.Token = fetchWork(t, c).Work.Arena.Token
		m.mu.Lock()
		err := m.arenaAction(a, nil)
		m.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		return waitArena(t, c)
	}
	send(arena.Action{Kind: "preview", Image: img, Mode: "balanced", Strategy: "repair", Files: []string{"add.go"}})
	w := send(arena.Action{Kind: "run"})
	if w.Run == nil || w.Run.Record.State != "passed" {
		t.Fatal(w)
	}
	// Branch identity matters even when the new checkout has identical bytes.
	cmd := exec.Command("git", "switch", "-c", "different")
	cmd.Dir = m.repoPath
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	w = send(arena.Action{Kind: "apply"})
	if w.Problem == "" || w.Ready || calls.Load() != 2 || m.sessionState() != core.StatePlanned {
		t.Fatal(w)
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !strings.Contains(string(b), "a - b") {
		t.Fatal("overwrote another branch")
	}
	send(arena.Action{Kind: "reset"})
	w = send(arena.Action{Kind: "preview", Image: img, Mode: "balanced", Files: []string{"add.go"}})
	if w.Preview == nil || w.Preview.Choice.Stats.Passed != 1 || w.Preview.Choice.Route.Strategy != "repair" || len(w.Preview.Alternatives) != 2 || calls.Load() != 2 {
		t.Fatalf("history did not route next run: %+v", w.Preview)
	}
}

// With WOODY_TEST_DRIVERS=1 and WOODY_TEST_IMAGE this runs both real CLI
// containers and four or five real test containers. Neither gets an API key.
func TestEngineeringChallenge(t *testing.T) {
	live := os.Getenv("WOODY_TEST_DRIVERS") == "1" && os.Getenv("WOODY_TEST_IMAGE") != ""
	if !live {
		t.Setenv("WOODY_TEST_IMAGE", "")
		t.Setenv("WOODY_STUB_DRIVERS", "yes")
	}
	m, c, img, calls := arenaFixture(t)
	waitFor(t, func() bool {
		_ = fetchWork(t, c)
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.sandbox != nil && m.sandbox.scanned
	})
	v := fetchWork(t, c).Work.Arena
	if len(v.Harnesses) != 3 || len(v.Members) != 8 || v.TaskKind != "fix" {
		t.Fatalf("wrong local drivers: %v (%d members)", v.Harnesses, len(v.Members))
	}
	var seq uint64
	step := func(a arena.Action) *arena.View {
		t.Helper()
		w := fetchWork(t, c).Work
		a.Token = w.Arena.Token
		seq++
		cmd := link.Command{Op: &link.Operation{Revision: w.Revision, Kind: "arena", Arena: &a, Confirmed: true}, Ticket: &link.WriteTicket{Sequence: seq, ID: rand.Text()}}
		err := c.Send(t.Context(), cmd)
		if err != nil {
			t.Fatal(a.Kind, err)
		}
		return waitArena(t, c)
	}
	a := arena.Action{Kind: "preview", Mode: "economy", Files: []string{"add.go"}, Image: img}
	// The default tie breaker avoids a CLI cold start. Explicit engine filters
	// cannot be bypassed by stale or fabricated member IDs.
	v = step(a)
	if v.Preview == nil || v.Preview.Harness != "" {
		t.Fatal("unexpected cold route")
	}
	a.Member = v.Preview.Choice.Route.Key
	step(arena.Action{Kind: "reset"})
	a.Harness = "codex"
	v = step(a)
	if v.Preview != nil || calls.Load() != 0 {
		t.Fatal("mismatched driver and provider admitted")
	}
	a.Member, a.Strategy = "", "repair"
	v = step(a)
	if v.Preview == nil || v.Preview.Harness != "codex" || v.Preview.HarnessImage == "" || calls.Load() != 0 {
		t.Fatalf("%+v %v", v.Preview, v.Problem)
	}
	v = step(arena.Action{Kind: "run"})
	if v.Run == nil || v.Run.Record.State != "passed" || v.Run.Record.Harness != "codex" || len(v.Profiles) != 1 || v.Profiles[0].Matching != 1 || calls.Load() != 2 {
		t.Fatalf("%+v %v", v.Run, v.Problem)
	}
	first := v.Run.Record.ID
	v = step(arena.Action{Kind: "challenge"})
	if v.Run != nil || v.Rival == nil || fetchWork(t, c).CanConfirm {
		t.Fatal("unlocked planned task")
	}
	v = step(a)
	if v.Preview != nil || v.Problem == "" {
		t.Fatal("same exact route admitted")
	}
	v = step(arena.Action{Kind: "recall"})
	if v.Run == nil || v.Run.Record.ID != first || v.Rival != nil || calls.Load() != 2 {
		t.Fatal("recall reran first route")
	}
	step(arena.Action{Kind: "challenge"})
	a.Harness, a.Strategy = "claude", "direct"
	a.Files, a.Image = []string{"add_test.go"}, "do-not-run-this"
	v = step(a)
	if v.Preview == nil || v.Preview.Harness != "claude" || v.Preview.Files[0] != "add.go" || !strings.HasPrefix(v.Preview.Image, img) || v.UsedCalls != 2 || calls.Load() != 2 {
		t.Fatalf("%+v %v", v.Preview, v.Problem)
	}
	step(arena.Action{Kind: "reset"})
	v = step(a)
	if v.Rival == nil || v.Preview == nil {
		t.Fatal("lost rival on editing")
	}
	v = step(arena.Action{Kind: "run"})
	if v.Run == nil || v.Run.Record.State != "failed" || v.Run.Record.Harness != "claude" || v.Rival == nil || v.Rival.Record.ID != first || len(v.Profiles) != 2 || v.UsedCalls != 3 || calls.Load() != 3 {
		t.Fatalf("%+v %v", v.Run, v.Problem)
	}
	tt := ui.NewTester(m.View, 1250, 810)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 3 {
		tt.Frame()
	}
	testui.Capture(t, tt, "woody-arena-duel")
	stale := arena.Action{Kind: "apply", Token: v.Token}
	m.mu.Lock()
	err := m.arenaAction(stale, nil)
	m.mu.Unlock()
	if err == nil {
		t.Fatal("approved failed challenger")
	}
	v = step(arena.Action{Kind: "swap"})
	if v.Run.Record.ID != first || v.Rival.Record.Harness != "claude" || calls.Load() != 3 {
		t.Fatal("results not swappable")
	}
	m.mu.Lock()
	expired := m.arenaAction(stale, nil)
	err = m.arenaAction(arena.Action{Kind: "apply", Token: v.Token}, nil)
	m.mu.Unlock()
	if expired == nil || err != nil {
		t.Fatal("stale approval", expired, err)
	}
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	if !strings.Contains(m.session.Task().Author().Name, "Codex") {
		t.Fatal("missing driver attribution")
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !strings.Contains(string(b), "a + b") || calls.Load() != 3 {
		t.Fatal("wrong patch published")
	}
}

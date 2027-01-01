package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/arena"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/team"
	"woody/internal/testui"
)

func TestEngineeringAutonomous(t *testing.T) {
	live := os.Getenv("WOODY_TEST_DRIVERS") == "1" && os.Getenv("WOODY_TEST_IMAGE") != ""
	if live {
		for _, engine := range []string{"codex", "claude", "opencode"} {
			t.Run(engine, func(t *testing.T) { engineeringAgentTask(t, engine) })
		}
		return
	}
	t.Setenv("WOODY_TEST_IMAGE", "")
	engineeringAgentTask(t, "api")
}

func engineeringAgentTask(t *testing.T, engine string) {
	live := engine != "api"
	m, c, img, _ := arenaFixture(t)
	var executor, judge atomic.Int32
	send := func(w http.ResponseWriter, text string) {
		b, _ := json.Marshal(text)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}],"usage":{"prompt_tokens":1000,"completion_tokens":100,"total_tokens":1100}}`, b)
	}
	actions := []string{
		`{"tool":"search","query":"Add"}`,
		`{"tool":"read","path":"add.go"}`,
		`{"tool":"edit","edits":[{"path":"add.go","old":"a - b","new":"a * b"}]}`,
		`{"tool":"test"}`,
		`{"tool":"edit","edits":[{"path":"add.go","old":"a * b","new":"a + b"}]}`,
	}
	serve := func(review bool) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			for _, bad := range []string{"do-not-share", "NO_SHARE", "TestAdd", "add_test.go", `"tools":`} {
				if bytes.Contains(b, []byte(bad)) {
					t.Errorf("leaked %q", bad)
				}
			}
			if review {
				if !bytes.Contains(b, []byte("higher-cost")) || !bytes.Contains(b, []byte("a + b")) || !bytes.Contains(b, []byte("1/1")) || bytes.Contains(b, []byte("a * b")) || bytes.Contains(b, []byte("History")) {
					t.Error("incomplete or unblinded review")
				}
				if judge.Add(1) == 1 {
					send(w, `{"quality":92,"approve":true,"findings":["Add 已恢复加法，原先失败的用例通过。"]}`)
				} else {
					send(w, `{"quality":95,"approve":false,"findings":["需要复查边界行为。"]}`)
				}
				return
			}
			n := int(executor.Add(1)-1) % len(actions)
			if !bytes.Contains(b, []byte("worker")) || !bytes.Contains(b, []byte("repair Add")) || n == 0 && bytes.Contains(b, []byte("a - b")) || n == 2 && !bytes.Contains(b, []byte("a - b")) || n == 4 && !bytes.Contains(b, []byte("Passed=false")) {
				t.Errorf("turn %d did not receive expected context", n)
			}
			send(w, actions[n])
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	a, b := serve(false), serve(true)
	m.mu.Lock()
	m.own[2].Route.Base = a
	m.own[0].Route.Base = b
	m.own[0].DisplayName = "Reviewer"
	m.mu.Unlock()
	waitFor(t, func() bool {
		_ = fetchWork(t, c)
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.sandbox != nil && m.sandbox.scanned
	})
	var seq uint64
	step := func(a arena.Action) *arena.View {
		t.Helper()
		w := fetchWork(t, c).Work
		seq++
		a.Token = w.Arena.Token
		a.AllowAutonomous = true
		if err := c.Send(t.Context(), link.Command{Op: &link.Operation{Kind: "arena", Arena: &a, Revision: w.Revision, Confirmed: true}, Ticket: &link.WriteTicket{Sequence: seq, ID: rand.Text()}}); err != nil {
			t.Fatalf("%s: %v", a.Kind, err)
		}
		if a.Kind == "apply" {
			return nil
		}
		return waitArena(t, c)
	}
	v := fetchWork(t, c).Work.Arena
	var judgeID, workerID string
	for _, member := range v.Members {
		if v.MemberHarness[member.ID] != "" {
			continue
		}
		if strings.Contains(member.Name, "higher-cost") {
			judgeID = member.ID
		} else {
			workerID = member.ID
		}
	}
	preview := arena.Action{Kind: "preview", Strategy: "autonomous", Mode: "balanced", Harness: engine, Image: img, Files: []string{"add.go"}, Reviewer: judgeID}
	if judgeID == "" || workerID == "" || !v.Autonomous {
		t.Fatal("missing routes")
	}
	bad := preview
	bad.Member = workerID
	bad.Harness = "api"
	bad.Reviewer = workerID
	if w := step(bad); w.Preview != nil || w.Problem != badJudge {
		t.Fatal("self-review admitted", w.Problem)
	}
	v = step(preview)
	if v.Preview == nil || v.Preview.Choice.Route.Calls != 6 || v.Preview.Reviewer == "" || v.Preview.Choice.Route.Limit != 5*36608+394240 || executor.Load() != 0 || judge.Load() != 0 {
		t.Fatalf("unexpected budget %+v %v", v.Preview, v.Problem)
	}
	m.mu.Lock()
	old := m.arenaAction(arena.Action{Kind: "run", Token: v.Token}, m.sandbox.owner)
	m.mu.Unlock()
	if old == nil {
		t.Fatal("legacy approval admitted")
	}
	v = step(arena.Action{Kind: "run"})
	if v.Run == nil || v.Run.Record.State != "passed" || !v.Run.Record.Approved || v.Run.Record.Quality != 92 || v.Run.Record.Tools != 5 || v.Run.Record.Repairs != 1 || v.UsedCalls != 6 || executor.Load() != 5 || judge.Load() != 1 || len(v.Profiles) != 1 || v.Profiles[0].Stats.Quality != 92 {
		t.Fatalf("run %+v %v worker=%d judge=%d", v.Run, v.Problem, executor.Load(), judge.Load())
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !bytes.Contains(b, []byte("a - b")) {
		t.Fatal("trial wrote to checkout")
	}
	if live {
		tt := ui.NewTester(m.View, 1280, 890)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for range 3 {
			tt.Frame()
		}
		testui.Capture(t, tt, "woody-autonomous-"+engine)
	} else {
		step(arena.Action{Kind: "reset"})
		v = step(preview)
		if v.Preview == nil || v.Preview.Choice.Stats.Reviewed != 1 {
			t.Fatal("missing profile")
		}
		v = step(arena.Action{Kind: "run"})
		if v.Run == nil || v.Run.Record.State != "failed" || v.Run.Record.Approved || !v.Run.Record.Reviewed || v.Run.After != "1/1" || v.UsedCalls != 12 || judge.Load() != 2 {
			t.Fatal("review did not veto passing patch", v.Run)
		}
		m.mu.Lock()
		err := m.arenaAction(arena.Action{Kind: "apply", Token: v.Token}, nil)
		m.mu.Unlock()
		if err == nil {
			t.Fatal("vetoed patch published")
		}
		step(arena.Action{Kind: "reset"})
		v = step(preview)
		if v.Preview != nil || v.Problem != noArenaRoute || executor.Load() != 10 {
			t.Fatal("quota bypassed", v.Problem)
		}
		return
	}
	step(arena.Action{Kind: "apply"})
	waitFor(t, func() bool { return m.sessionState() == core.StateReviewing })
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !bytes.Contains(b, []byte("a + b")) {
		t.Fatal("wrong patch published")
	}
}

func TestEngineeringAgentContracts(t *testing.T) {
	for _, s := range []string{`{"tool":"shell"}`, `{"tool":"read","path":"x","token":"secret"}`, `{"tool":"edit","edits":[{"path":"x","old":"b"}]}`, `{"tool":"test","tool":"read"}`, `{"tool":"test"}{}`, `{"tool":"search","query":""}`} {
		if _, err := parseAction(s); err == nil {
			t.Error("bad action", s)
		}
	}
	for _, s := range []string{`{"quality":97,"approve":true}`, `{"quality":90,"findings":["ok"],"approve":false,"approve":true}`, `{"approve":true,"quality":101,"findings":["ok"]}`, `{"approve":true,"quality":90,"findings":["x\u202e"]}`, `{"approve":true,"quality":90,"findings":[null]}`} {
		if _, err := parseVerdict(s); err == nil {
			t.Error("bad verdict", s)
		}
	}
}

func TestEngineeringAgentScope(t *testing.T) {
	w := agentWork{plan: &arenaPlan{preview: arena.Preview{Files: []string{"one.go", "two.go"}}}, progress: func(arena.Run) bool { return true }, start: time.Now(), seen: map[string]bool{}, src: map[string]string{"one.go": "func Sum()", "two.go": "func Sub()"}}
	w.run.Record.Calls = 5
	for _, a := range []arena.ToolAction{
		{Tool: "read", Path: "../secret"},
		{Tool: "edit", Edits: []arena.ToolEdit{{Path: "two.go", Old: "func", New: "new"}}},
		{Tool: "test"},
	} {
		if _, _, e := w.perform(t.Context(), a); e == nil {
			t.Fatal("accepted", a)
		}
	}
	if s := w.search("Sum"); !strings.Contains(s, "one.go") || strings.Contains(s, "Sub") || w.seen["two.go"] {
		t.Fatal(s)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, e := w.perform(ctx, arena.ToolAction{Tool: "read", Path: "two.go"}); e == nil || w.seen["two.go"] {
		t.Fatal("read after cancellation")
	}
}

func TestEngineeringAgentRoutes(t *testing.T) {
	worker := arenaMember{cfg: provider.ConfiguredAgent{ID: "worker", ModelID: "model", Route: provider.Route{Base: "https://host/v1", Context: 65536, MaxOutput: 2048, InputRate: 1, OutputRate: 2}}, candidate: arena.Candidate{ID: strings.Repeat("a", 64)}}
	judge := worker
	judge.cfg.ID = "judge"
	judge.cfg.Route.Base = "https://HOST:443/alias"
	judge.candidate.ID = strings.Repeat("b", 64)
	if judge.independent(worker) {
		t.Fatal("alias self-review")
	}
	judge.cfg.ModelID = "judge"
	p := arenaPlan{selected: worker, reviewer: judge, sources: map[string]string{"a.go": "abc"}}
	m := []arenaMember{worker, judge}
	a := arena.Action{Member: worker.candidate.ID}
	routes, e := p.routes(m, a)
	if e != nil || len(routes) != 2 {
		t.Fatal("legacy consent changed")
	}
	a.AllowAutonomous = true
	routes, e = p.routes(m, a)
	if e != nil || len(routes) != 3 {
		t.Fatal(e, routes)
	}
	p.sources = map[string]string{"a.go": "a", "b.go": "b", "c.go": "c", "d.go": "d", "e.go": "e"}
	routes, e = p.routes(m, a)
	if e != nil || len(routes) != 1 || routes[0].Strategy != "autonomous" {
		t.Fatal("broadened direct scope", e, routes)
	}
	r := routes[0]
	for _, tc := range []struct {
		input              string
		approved, reviewed bool
	}{
		{`{"approve":true,"quality":69,"findings":["almost"]}`, false, true},
		{`{"approve":true,"quality":70,"findings":["verified"]}`, true, true},
		{`{"approve":true,"quality":71}`, false, false},
	} {
		w := agentWork{plan: &p, start: time.Now(), green: true, edits: []team.Edit{{Path: "a.go"}}, progress: func(arena.Run) bool { return true }}
		w.run.Record = arena.Record{Route: r, Calls: 5, Tools: 5}
		calls := 0
		probe := func(context.Context, string, string) (provider.CallResult, error) {
			calls++
			return provider.CallResult{Text: tc.input}, nil
		}
		e := w.assess(t.Context(), probe)
		if (e == nil) != tc.approved || w.run.Record.Approved != tc.approved || w.run.Record.Reviewed != tc.reviewed || !w.run.Record.Estimated || w.run.Record.Cost != judge.grant() {
			t.Fatal(e, w.run.Record)
		}
		if _, e = w.request(t.Context(), judge, probe, "task", "data"); e == nil || calls != 1 {
			t.Fatal("extra grant")
		}
	}
	w := agentWork{plan: &p, start: time.Now(), progress: func(arena.Run) bool { return false }}
	w.run.Record.Route = r
	if _, e = w.request(t.Context(), worker, nil, "task", "data"); e == nil || w.run.Record.Calls != 0 {
		t.Fatal("grant after revocation")
	}
}

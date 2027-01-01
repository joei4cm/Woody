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
			t.Run(engine, func(t *testing.T) { engineeringAgentTask(t, engine, "") })
		}
		return
	}
	t.Setenv("WOODY_TEST_IMAGE", "")
	engineeringAgentTask(t, "api", "")
}

func TestEngineeringReviewReturn(t *testing.T) {
	if os.Getenv("WOODY_TEST_DRIVERS") == "1" && os.Getenv("WOODY_TEST_IMAGE") != "" {
		engineeringAgentTask(t, "codex", "pass")
		return
	}
	t.Setenv("WOODY_TEST_IMAGE", "")
	for _, scenario := range []string{"pass", "changed", "regression", "veto"} {
		t.Run(scenario, func(t *testing.T) { engineeringAgentTask(t, "api", scenario) })
	}
}

func TestEngineeringAgentRelay(t *testing.T) {
	if os.Getenv("WOODY_TEST_DRIVERS") == "1" && os.Getenv("WOODY_TEST_IMAGE") != "" {
		engineeringAgentTask(t, "codex", "relay")
		return
	}
	t.Setenv("WOODY_TEST_IMAGE", "")
	for _, scenario := range []string{"relay", "relay-rotated", "relay-stale"} {
		t.Run(scenario, func(t *testing.T) { engineeringAgentTask(t, "api", scenario) })
	}
}

func engineeringAgentTask(t *testing.T, engine, scenario string) {
	revise := scenario != ""
	relay := strings.HasPrefix(scenario, "relay")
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
	if revise {
		actions = append(actions, `{"tool":"read","path":"add.go"}`, `{"tool":"edit","edits":[{"path":"add.go","old":"func Add","new":"// Add returns the sum of two integers.\nfunc Add"}]}`)
	}
	if scenario == "regression" {
		actions[6] = `{"tool":"edit","edits":[{"path":"add.go","old":"a + b","new":"a * b"}]}`
	}
	serve := func(review, receiving bool) string {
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
				attempt := judge.Add(1)
				if revise && attempt == 1 {
					send(w, `{"quality":63,"approve":false,"findings":["Add 缺少导出函数说明，请补充。"]}`)
					return
				}
				if revise && (bytes.Contains(b, []byte("缺少导出")) || !bytes.Contains(b, []byte("returns the sum"))) {
					t.Error("second review was biased or incomplete")
				}
				if attempt == 1 || revise && scenario != "veto" {
					send(w, `{"quality":92,"approve":true,"findings":["Add 已恢复加法，原先失败的用例通过。"]}`)
				} else {
					send(w, `{"quality":95,"approve":false,"findings":["需要复查边界行为。"]}`)
				}
				return
			}
			n := int(executor.Add(1)-1) % len(actions)
			if receiving != (relay && n >= 5) {
				t.Error("wrong recipient", n)
			}
			if receiving {
				for _, want := range []string{"successor-worker", "ChangedFiles", "Verified", "1/1", "add.go", "接替", "边界检查"} {
					if !bytes.Contains(b, []byte(want)) {
						t.Error("missing relay context", want)
					}
				}
				for _, bad := range []string{"higher-cost", "a * b", "a - b", "JudgeSecret", "initial specialty", "63/100"} {
					if bytes.Contains(b, []byte(bad)) {
						t.Error("leaked first attempt", bad)
					}
				}
			}
			if !bytes.Contains(b, []byte("worker")) || !bytes.Contains(b, []byte("repair Add")) || n == 0 && bytes.Contains(b, []byte("a - b")) || n == 2 && !bytes.Contains(b, []byte("a - b")) || n == 4 && !bytes.Contains(b, []byte("Passed=false")) {
				t.Errorf("turn %d did not receive expected context", n)
			}
			if n >= 5 && (!bytes.Contains(b, []byte("缺少导出")) || n == 6 && !bytes.Contains(b, []byte("a + b"))) {
				t.Error("lost rejection context")
			}
			send(w, actions[n])
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	a, b := serve(false, false), serve(true, false)
	var target string
	if relay {
		target = serve(false, true)
	}
	m.mu.Lock()
	m.own[2].Route.Base = a
	m.own[0].Route.Base = b
	m.own[0].DisplayName = "Reviewer"
	if relay {
		m.own[2].Specialty = "initial specialty"
		receiver := m.own[2]
		receiver.ID, receiver.ModelID, receiver.DisplayName = "sage", "successor-worker", "Sage"
		receiver.Specialty = "边界检查"
		receiver.Route.Base = target
		receiver.Route.InputRate = 2
		tooMuch := receiver
		tooMuch.ID, tooMuch.ModelID, tooMuch.Route.InputRate = "expensive", "expensive-worker", 40
		m.own = append(m.own, receiver, tooMuch)
	}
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
		} else if strings.Contains(member.Name, "· worker ·") {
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
	if revise {
		if v.Run == nil || v.Run.Record.State != "failed" || v.RevisionLimit != 2*36608+394240 || v.Run.Record.Approved || v.UsedCalls != 6 {
			t.Fatalf("rejection %+v %s", v.Run, v.Problem)
		}
		prior := v.Run.Record.ID
		m.mu.Lock()
		for _, a := range []arena.Action{{Kind: "apply", Token: v.Token, AllowAutonomous: true}, {Kind: "revise", Token: v.Token}, {Kind: "revise", Token: v.Token, AllowAutonomous: true, Files: []string{"other.go"}}} {
			if m.arenaAction(a, nil) == nil {
				t.Error("accepted invalid action", a)
			}
		}
		m.mu.Unlock()
		if scenario == "changed" {
			if err := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte("package tiny\n"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		oldToken := v.Token
		revision := arena.Action{Kind: "revise"}
		if relay {
			if len(v.Relays) != 1 || !v.Relays[0].Recommended || !strings.Contains(v.Relays[0].Name, "Sage") || v.Relays[0].Choice.Route.Limit != 2*69120+394240 || v.Relays[0].Choice.Route.Reviewer != judgeID || v.Relays[0].Choice.Why.Eligible != 1 || executor.Load() != 5 {
				t.Fatalf("relay options %+v", v.Relays)
			}
			revision.Member = v.Relays[0].Choice.Route.Key
			m.mu.Lock()
			for _, bad := range []string{v.Run.Record.Route.Key, judgeID, "missing"} {
				if m.arenaAction(arena.Action{Kind: "revise", AllowAutonomous: true, Member: bad, Token: oldToken}, nil) == nil {
					t.Error("unlisted relay accepted")
				}
			}
			if scenario == "relay-rotated" {
				m.own[3].Route.InputRate = 3
				if m.arenaAction(arena.Action{Kind: "revise", AllowAutonomous: true, Member: revision.Member, Token: oldToken}, nil) == nil {
					t.Error("accepted a new tariff without consent")
				}
				view := m.arenaView()
				m.mu.Unlock()
				if view.Ready || len(view.Relays) != 0 || view.UsedCalls != 6 || executor.Load() != 5 {
					t.Fatal("candidate was not invalidated")
				}
				return
			}
			m.mu.Unlock()
			if scenario == "relay-stale" {
				if err := os.WriteFile(filepath.Join(m.repoPath, "add.go"), []byte("package tiny\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
		v = step(revision)
		if scenario == "changed" || scenario == "relay-stale" {
			if v.Run == nil || v.Run.Record.ID != prior || v.UsedCalls != 6 || v.Ready || v.RevisionLimit != 0 || executor.Load() != 5 || judge.Load() != 1 {
				t.Fatal("changed snapshot admitted", v)
			}
			return
		}
		if scenario == "regression" || scenario == "veto" {
			reviewed := scenario == "veto"
			if v.Run == nil || v.Run.Record.State != "failed" || v.Run.Record.Reviewed != reviewed || v.Run.Record.Approved || v.UsedCalls != 9 || v.RevisionLimit != 0 || (judge.Load() == 2) != reviewed || v.Profiles[0].Recovered != 0 {
				t.Fatal("failed revision advanced", v.Run)
			}
			m.mu.Lock()
			for _, kind := range []string{"revise", "apply", "challenge"} {
				if m.arenaAction(arena.Action{Kind: kind, Token: v.Token, AllowAutonomous: true}, nil) == nil {
					t.Error("accepted after failure", kind)
				}
			}
			m.mu.Unlock()
			return
		}
		if v.Run == nil || v.Run.Prior == nil || v.Run.Prior.Quality != 63 || v.Run.Record.Route.RevisionOf != prior || v.Run.Record.Quality != 92 || v.Run.Record.State != "passed" || v.Run.Record.Calls != 3 || v.UsedCalls != 9 || v.RevisionLimit != 0 || executor.Load() != 7 || judge.Load() != 2 || !strings.Contains(v.Run.Amendment, "returns the sum") || strings.Contains(v.Run.Amendment, "a - b") || !strings.Contains(v.Run.Diff, "a - b") {
			t.Fatalf("revision %+v %s worker=%d judge=%d", v.Run, v.Problem, executor.Load(), judge.Load())
		}
		if relay {
			if !strings.Contains(v.Run.Prior.Name, "Kai") || !strings.Contains(v.Run.Name, "Sage") || v.Run.Record.Route.Key != revision.Member || v.Run.Record.RelayFrom == "" || v.Run.Record.Route.Reviewer != judgeID || len(v.Relays) != 0 || v.UsedCost != 5*36608+2*394240+2*69120 {
				t.Fatalf("relay settlement %+v", v)
			}
			if len(v.Profiles) != 2 || v.Profiles[0].Stats.Runs != 1 || v.Profiles[0].Recovered != 0 || v.Profiles[1].Key != revision.Member || v.Profiles[1].Stats.Runs != 0 || v.Profiles[1].Recovered != 1 {
				t.Fatalf("cross-agent attribution %+v", v.Profiles)
			}
		} else if len(v.Profiles) != 1 || v.Profiles[0].Recovered != 1 || v.Profiles[0].Revisions != 1 || v.Profiles[0].Stats.Runs != 1 || v.Profiles[0].Stats.Passed != 0 {
			t.Fatalf("biased profile %+v", v.Profiles)
		}
		m.mu.Lock()
		for _, token := range []string{oldToken, v.Token} {
			if m.arenaAction(arena.Action{Kind: "revise", Token: token, AllowAutonomous: true}, nil) == nil {
				t.Error("repeated revision")
			}
		}
		m.mu.Unlock()
	} else if v.Run == nil || v.Run.Record.State != "passed" || !v.Run.Record.Approved || v.Run.Record.Quality != 92 || v.Run.Record.Tools != 5 || v.Run.Record.Repairs != 1 || v.UsedCalls != 6 || executor.Load() != 5 || judge.Load() != 1 || len(v.Profiles) != 1 || v.Profiles[0].Stats.Quality != 92 {
		t.Fatalf("run %+v %v worker=%d judge=%d", v.Run, v.Problem, executor.Load(), judge.Load())
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !bytes.Contains(b, []byte("a - b")) {
		t.Fatal("trial wrote to checkout")
	}
	if live || revise {
		tt := ui.NewTester(m.View, 1280, 890)
		tt.SetLocale("zh-Hans")
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for range 3 {
			tt.Frame()
		}
		if revise {
			if !tt.HasText("63 → 92") || !tt.HasText("本次返修") || tt.HasText("同题挑战") {
				t.Fatal(tt.Texts())
			}
			if err := tt.Click("本次返修"); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				tt.Frame()
			}
			if relay {
				testui.Capture(t, tt, "woody-relay-"+engine)
			} else {
				testui.Capture(t, tt, "woody-revision-"+engine)
			}
		} else {
			testui.Capture(t, tt, "woody-autonomous-"+engine)
		}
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
		if m.arenaAction(arena.Action{Kind: "revise", Token: v.Token, AllowAutonomous: true}, nil) != arena.ErrBudget {
			t.Error("over-budget revision")
		}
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
	if task := m.session.Live().Task; relay && (task.Author().ID != "sage" || task.AgentRef.ID != "fake") {
		t.Fatal("publication not attributed to successor")
	}
	if b, _ := os.ReadFile(filepath.Join(m.repoPath, "add.go")); !bytes.Contains(b, []byte("a + b")) || revise && !bytes.Contains(b, []byte("returns the sum")) {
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

func TestEngineeringReviewStopReasons(t *testing.T) {
	w := agentWork{}
	check := func(reason string) {
		t.Helper()
		if e := w.assess(t.Context(), nil); e == nil || e.Error() != reason {
			t.Fatal(e, reason)
		}
	}
	check(badArenaPatch)
	w.edits = []team.Edit{{Path: "a.go"}}
	w.run.After = "0/0"
	check(buildBlocked)
	w.run.After = "1/1"
	w.reduced = true
	check(fewerTests)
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

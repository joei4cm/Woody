package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
)

func TestCodingRepairAndUndo(t *testing.T) {
	repo := fixture(t)
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("never-shared"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		data := string(b)
		if strings.Contains(data, "never-shared") || !strings.Contains(data, "find_symbol") {
			t.Error("unexpected tools or secret")
		}
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, `{"content":[{"type":"tool_use","name":"find_symbol","input":{"query":"Add"}},{"type":"tool_use","name":"read_file","input":{"path":"add.go","line":1}}]}`)
		case 2:
			if !strings.Contains(data, "a + b") {
				t.Error("missing source")
			}
			io.WriteString(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"a + b","new":"a - b"}},{"type":"tool_use","name":"create_file","input":{"path":"sub.go","content":"package tiny\nfunc Sub(a,b int)int{return a-b}\n"}}]}`)
		case 3:
			if !strings.Contains(data, "TestAdd") || !strings.Contains(data, "测试输出提及的授权位置") || !strings.Contains(data, "add_test.go") {
				t.Error("missing failed test output")
			}
			io.WriteString(w, `{"content":[{"type":"tool_use","name":"read_file","input":{"path":"add.go","line":1}}]}`)
		case 4:
			if !strings.Contains(data, "a - b") {
				t.Error("stale snapshot")
			}
			io.WriteString(w, `{"content":[{"type":"tool_use","name":"apply_patch","input":{"edits":[{"path":"add.go","old":"a - b","new":"b + a"},{"path":"add.go","old":"func Add","new":"// Add sums arguments.\nfunc Add"}]}}]}`)
		default:
			t.Error("unbounded request")
		}
	}))
	defer srv.Close()
	s := core.New(&providerAgent{cfg: provider.ConfiguredAgent{ModelID: "m", Route: provider.Route{Base: srv.URL, Edit: true}}})
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	_, e := s.OpenRepo(repo)
	must(e)
	before, e := baseline.CaptureBaseline(repo)
	must(e)
	must(s.DraftTask("add subtraction"))
	must(s.ConfigureDraft(agent.Verification{}, "", []core.ContextRef{{Kind: "scope", ID: "."}, {Kind: "repair"}}))
	must(s.Plan(t.Context()))
	if calls.Load() != 0 {
		t.Fatal("premature model call")
	}
	must(s.Confirm(t.Context()))
	r := s.Review()
	if r == nil || len(r.Files) != 2 || r.TestStatus != core.TestPassed || !strings.Contains(r.Diff, "sums arguments") || calls.Load() != 4 {
		t.Fatalf("review=%+v failure=%+v calls=%d", r, s.Failure(), calls.Load())
	}
	must(s.Revert())
	if ok, diff := baseline.BaselineEqual(repo, before); !ok {
		t.Fatal(diff)
	}
}
func TestCodeScopeGuards(t *testing.T) {
	repo := fixture(t)
	must := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.Mkdir(filepath.Join(repo, "lib"), 0755))
	must(os.WriteFile(filepath.Join(repo, "lib", "large.go"), []byte("package lib\n"+strings.Repeat("// hello\n", 4000)+"func End(){}"), 0644))
	must(os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("lib/unused.go\n"), 0644))
	must(os.Symlink("../add.go", filepath.Join(repo, "lib", "redirect")))
	base, e := baseline.CaptureBaseline(repo)
	must(e)
	if _, err := openCode(t.Context(), agent.Request{Scopes: []string{"lib"}, Repo: repo, BaselineID: base.ID}); err == nil {
		t.Fatal("old file grant became recursive")
	}
	v, e := openCode(t.Context(), agent.Request{Scopes: []string{"lib/"}, Repo: repo, BaselineID: base.ID})
	must(e)
	read := func(p string) (string, error) {
		return v.query(t.Context(), provider.Action{Name: "read_file", Path: p, Line: 4002})
	}
	for _, p := range []string{"add.go", "lib/redirect", "lib/../add.go", ".git/config", "lib/.env"} {
		if _, err := read(p); err == nil {
			t.Fatal(p)
		}
	}
	if s, e := read("lib/large.go"); e != nil || !strings.Contains(s, "func End") {
		t.Fatal(s, e)
	}
	for _, p := range []string{"outside.go", "lib/unused.go", "lib/.env", "lib/../secret", "lib/key.pem", "lib/a:txt"} {
		if _, err := v.edits(t.Context(), []provider.Action{{Name: "create_file", Path: p, Content: "x"}}, nil); err == nil {
			t.Fatal(p)
		}
	}
	edits, e := v.edits(t.Context(), []provider.Action{{Name: "move_file", Path: "lib/large.go", Destination: "lib/moved.go"}}, nil)
	must(e)
	if len(edits) != 2 || !edits[0].Delete || !edits[1].Create {
		t.Fatal("invalid move")
	}
	if _, e := replacements(map[string]string{"f": "abcd"}, []provider.Edit{{Path: "f", Old: "abc", New: "xx"}, {Path: "f", Old: "bc", New: "yy"}}); e == nil {
		t.Fatal("overlap")
	}
}
func TestRemoteCodingConsent(t *testing.T) {
	t.Setenv("WOODY_LSP_RUST", filepath.Join(t.TempDir(), "private-binary"))
	t.Setenv("WOODY_LSP_PYTHON", "")
	t.Setenv("WOODY_LSP_TYPESCRIPT", "")
	m := workspaceModel(t)
	m.own = []provider.ConfiguredAgent{{ID: "native", DisplayName: "Native", ModelID: "m", Route: provider.Route{Base: "http://127.0.0.1:1", Edit: true}}}
	m.SelectAgent("provider:native")
	full := grantWork(t, m, true)
	w := fetchWork(t, full).Work
	if !w.CanCode || w.ConfiguredLSP != "Rust" || w.TextOnlyLanguages != "TS/JS · Python" {
		t.Fatal("missing capabilities")
	}
	op := link.Operation{Kind: "send", Text: "update", Mode: "execute", Path: "add.go", ScopedCode: true, AutoRepair: true}
	operate(t, full, op)
	waitFor(t, func() bool { return fetchWork(t, full).CanConfirm })
	snap := fetchWork(t, full)
	if !snap.Work.ScopedCode || !snap.Work.AutoRepair || len(snap.Scope) != 2 {
		t.Fatal("no explicit permission review")
	}
}

func TestCodingBudgets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		repair bool
		calls  int
	}{{"no-consent", false, 2}, {"repair-limit", true, 6}, {"repeat-read", true, 2}, {"call-limit", true, 8}} {
		t.Run(tc.name, func(t *testing.T) {
			path := fixture(t)
			b, e := baseline.CaptureBaseline(path)
			if e != nil {
				t.Fatal(e)
			}
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				switch {
				case tc.name == "call-limit":
					fmt.Fprintf(w, `{"content":[{"type":"tool_use","name":"search_code","input":{"query":"q%d"}}]}`, n)
				case tc.name == "repeat-read" || n%2 == 1:
					io.WriteString(w, `{"content":[{"type":"tool_use","name":"read_file","input":{"path":"add.go","line":1}}]}`)
				default:
					fmt.Fprintf(w, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"add.go","old":"func Add","new":"// round %d\nfunc Add"}}]}`, n)
				}
			}))
			defer srv.Close()
			q := agent.Request{Repo: path, BaselineID: b.ID, Scopes: []string{"."}, Description: "update", Repair: tc.repair, Verification: agent.Verification{Command: "git rev-parse --verify unknown-reference"}}
			result, e := codingRun(t.Context(), provider.ConfiguredAgent{ModelID: "m", Route: provider.Route{Base: srv.URL, Edit: true}}, q, nil)
			if int(calls.Load()) != tc.calls {
				t.Fatalf("calls %d, err %v", calls.Load(), e)
			}
			if tc.name == "repeat-read" || tc.name == "call-limit" {
				if e == nil {
					t.Fatal("missing stop")
				}
			} else if e != nil || result.TestExit == nil || *result.TestExit == 0 {
				t.Fatal("failure evidence lost", e)
			}
		})
	}
}

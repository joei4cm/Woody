package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/provider"
)

func TestScopedLSP(t *testing.T) {
	repo := fixture(t)
	for _, p := range []string{"main.py", "private.py"} {
		if e := os.WriteFile(filepath.Join(repo, p), []byte("print(1)"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	b, e := baseline.CaptureBaseline(repo)
	if e != nil {
		t.Fatal(e)
	}
	v, e := openCode(t.Context(), agent.Request{Repo: repo, Scopes: []string{"main.py"}, BaselineID: b.ID})
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("WOODY_LSP_PYTHON", "")
	action := provider.Action{Name: "inspect_symbol", Path: "private.py", Query: "print", Line: 1}
	if _, e = v.query(t.Context(), action); e == nil {
		t.Fatal("out of scope")
	}
	action.Path = "main.py"
	if got, e := v.query(t.Context(), action); e != nil || got != lexicalFallback {
		t.Fatal(got, e)
	}
	t.Setenv("WOODY_LSP_PYTHON", filepath.Join(t.TempDir(), "missing"))
	for i := 0; i < 2; i++ {
		if got, e := v.query(t.Context(), action); e != nil || got != lexicalFallback || len(v.answers) != 1 {
			t.Fatal(got, e)
		}
	}
	for i := 2; i <= 7; i++ {
		action.Line = i
		got, e := v.query(t.Context(), action)
		if e != nil || i == 7 && !strings.Contains(got, "limit") {
			t.Fatal(got, e)
		}
	}
	if len(v.read) != 0 {
		t.Fatal("lookup granted edits")
	}
}

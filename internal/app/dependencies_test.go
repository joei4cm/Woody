package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/provider"
)

func TestScopeSemantics(t *testing.T) {
	repo := fixture(t)
	b, e := baseline.CaptureBaseline(repo)
	if e != nil {
		t.Fatal(e)
	}
	v, e := openCode(t.Context(), agent.Request{Repo: repo, BaselineID: b.ID, Scopes: []string{"add.go"}})
	if e != nil {
		t.Fatal(e)
	}
	text, err := v.query(t.Context(), provider.Action{Name: "find_references", Query: "Add"})
	if err != nil || !strings.Contains(text, "def add.go") || strings.Contains(text, "add_test.go") {
		t.Fatal(text, err)
	}
	if _, e = v.query(t.Context(), provider.Action{Name: "inspect_symbol", Query: "Add", Path: "add_test.go", Line: 4}); e == nil {
		t.Fatal("out-of-scope lookup")
	}
	if len(v.read) != 0 {
		t.Fatal("semantic lookup granted edit capability")
	}
	links, e := scanLinks(t.Context(), repo, []string{"add.go", "add_test.go"})
	if e != nil || !links["add_test.go"]["add.go"] {
		t.Fatal(e, links)
	}
}
func TestDependencyBar(t *testing.T) {
	m := collaborationModel(t)
	m.draft = "实现\n验证"
	tt := ui.NewTester(m.View, 1024, 720)
	tt.Frame()
	clickSave(t, tt, "自动接力", "手动分工", "协作画布")
	m.flow.nodes[0].Scope = "add.go"
	m.flow.nodes[1].Scope = "add.go"
	tt.Advance(time.Second)
	tt.Frame()
	clickSave(t, tt, "01 → 02")
	if len(m.flow.nodes[1].After) != 1 || m.flow.nodes[1].After[0] != 0 {
		t.Fatal("edge not applied")
	}
}

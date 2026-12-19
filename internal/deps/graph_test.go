package deps

import (
	"slices"
	"testing"
)

func TestEdges(t *testing.T) {
	nodes := []Node{{Scope: "src"}, {Scope: "src/main.go"}, {Scope: "src2"}, {Scope: "src/main_test.go", After: []int{1}}, {Role: Review, After: []int{3, 2}}}
	g := Analyze(nodes, nil)
	if g.Suggestions[0] != (Suggestion{0, 1, Overlap}) || !slices.Equal(g.Waves[0], []int{0, 1, 2}) {
		t.Fatal(g)
	}
	nodes[1].After = []int{0}
	if g = Analyze(nodes, nil); len(g.Suggestions) != 0 || len(g.Waves) != 4 {
		t.Fatal(g)
	}
	nodes[0].After = []int{4}
	if len(Analyze(nodes, nil).Waves) != 0 {
		t.Fatal("cycle missed")
	}
}
func TestReverse(t *testing.T) {
	n := []Node{{Scope: "main.go"}, {Scope: "lib.go"}}
	g := Analyze(n, map[string]map[string]bool{"main.go": {"lib.go": true}})
	if !slices.Equal(g.Suggestions, []Suggestion{{1, 0, Reference}}) {
		t.Fatal(g)
	}
	n[1].After = []int{0}
	if len(Analyze(n, nil).Suggestions) > 0 {
		t.Fatal("ignored user order")
	}
}

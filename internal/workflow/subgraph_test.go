package workflow

import (
	"slices"
	"testing"
)

func TestSubgraphKeepsOnlyUpstreamAndRemapsWires(t *testing.T) {
	g := canvasSample()
	unrelated, shared := g.Nodes[0].ID, g.Nodes[1].ID
	v1, v2, join := g.Nodes[2].ID, g.Nodes[3].ID, g.Nodes[4].ID
	g.Node(unrelated).Text = "" // Not ready, but not an input anymore.
	if !g.Connect(shared, v1) || !g.Disconnect(v1, join) || !g.Connect(v1, join) {
		t.Fatal("fixture wiring")
	}
	g.Node(shared).Sampling = Sampling{Steps: 18, Seed: 42}
	g.Add("video") // An unfinished video should not block playback.
	if _, _, err := g.Compile(); err == nil {
		t.Fatal("fixture should not compile as a whole")
	}
	branch, err := g.Subgraph(join)
	if err != nil || branch.Selected != join || len(branch.Nodes) != 4 || branch.Aspect != g.Aspect || branch.Image != g.Image {
		t.Fatal("wrong target or settings", err)
	}
	for i, id := range []int{shared, v1, v2, join} {
		if !equalNode(branch.Nodes[i], *g.Node(id)) {
			t.Fatal("order, identity or settings changed", i)
		}
	}
	r, _, err := branch.Compile()
	if err != nil || !slices.Equal(r.Steps[1].Inputs, []int{0}) || !slices.Equal(r.Steps[2].Inputs, []int{0}) || !slices.Equal(r.Steps[3].Inputs, []int{2, 1}) {
		t.Fatal("incorrect order or duplicated shared dependency", err)
	}
	branch.Node(join).Inputs[0] = 0
	branch.Node(shared).Text = "mutated"
	if g.Node(join).Inputs[0] != v2 || g.Node(shared).Text == "mutated" {
		t.Fatal("branch aliases source graph")
	}
	shot, err := g.Subgraph(shared)
	if err != nil || len(shot.Nodes) != 1 || shot.Nodes[0].ID != shared {
		t.Fatal("downstream nodes were included", err)
	}
	g.SetModel(v2, wanT2V)
	textOnly, err := g.Subgraph(v2)
	if err != nil || len(textOnly.Nodes) != 1 || len(textOnly.Nodes[0].Inputs) != 0 {
		t.Fatal("text-to-video retained a shot", err)
	}
}

func TestSubgraphRejectsInvalidOrIncompleteTargets(t *testing.T) {
	g := canvasSample()
	shot, video, join := g.Nodes[0].ID, g.Nodes[2].ID, g.Nodes[4].ID
	reject := func(target int) {
		t.Helper()
		if branch, err := g.Subgraph(target); err == nil || len(branch.Nodes) != 0 {
			t.Fatal("invalid target produced runnable output", target)
		}
	}
	reject(0)
	reject(-1)
	g.Node(shot).Text = ""
	reject(shot)
	reject(video)
	reject(join)
	g.Remove(video)
	reject(video)
	reject(join)
	g.Node(shot).Text = "ready"
	g.Node(join).Inputs = []int{shot} // Even an unrelated malformed edge is unsafe.
	reject(shot)
}

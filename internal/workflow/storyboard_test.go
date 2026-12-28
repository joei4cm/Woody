package workflow

import (
	"reflect"
	"slices"
	"testing"
)

func TestStorySequence(t *testing.T) {
	const wan = "wan2.1_i2v_480p_14b_fp16.safetensors"
	g, err := Storyboard(`{"steps":[{"tool":"md","text":"notes"},{"tool":"shot","text":"morning"},{"tool":"shot","text":"dusk"}],"clips":[{"frame":2,"motion":"pan right"},{"frame":2,"end":3,"motion":"sunset"},{"frame":0,"motion":"sky"}],"order":[3,2,1],"aspect":"9:16"}`, []string{Soul, SeedanceFrame, SeedanceText, wan, "sdxl.safetensors"})
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := g.Compile()
	if err != nil || g.Image != "sdxl.safetensors" || r.Steps[3].Model != wan || r.Steps[4].Model != SeedanceFrame || !slices.Equal(r.Steps[4].Inputs, []int{1, 2}) || r.Steps[5].Model != SeedanceText || !slices.Equal(r.Steps[6].Inputs, []int{5, 4, 3}) || r.CloudApproved || r.Aspect != "9:16" {
		t.Fatal(err, r)
	}
	raw := "{\"clips\":[{\"frame\":0,\"motion\":\"sky\"}]}"
	g, err = Storyboard("\x60\x60\x60json\n"+raw+"\n\x60\x60\x60", nil)
	if err != nil || len(g.Nodes) != 1 || g.Nodes[0].Model != "" || g.Nodes[0].Text != "sky" {
		t.Fatal(err, g)
	}
	for _, s := range []string{`{}`, raw + " {}", `{"clips":[{"frame":0,"motion":"a","model":"bad"}]}`, `{"steps":[{"tool":"md","text":"a"}],"clips":[{"frame":1,"motion":"broken"}]}`, `{"clips":[{"motion":"broken"}]}`, `{"clips":[{"frame":0,"motion":"a"},{"frame":0,"motion":"b"}],"order":[1,1]}`, `{"clips":[{"frame":0,"motion":"a"}],"approve":true}`} {
		if _, err := Storyboard(s, []string{SeedanceText}); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestSweepGraph(t *testing.T) {
	g, err := Storyboard(`{"steps":[{"tool":"shot","text":"forest"}],"clips":[{"frame":1,"motion":"wind"},{"frame":1,"motion":"rain"}],"order":[2,1]}`, []string{"sdxl.safetensors", SeedanceFrame})
	if err != nil {
		t.Fatal(err)
	}
	src := g.Nodes[0].ID
	before := g.Clone()
	x := NewSweep("CFG", Sampling{Seed: 42})
	if err = g.AddSweep(src, x); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{4.5, 6, 7.5} {
		n := g.Nodes[i+1]
		if n.Sampling.CFG != want || n.Sampling.Seed != 42 || n.ID == src || n.Text != "forest" {
			t.Fatal(n)
		}
	}
	if !reflect.DeepEqual(g.Nodes[0], before.Nodes[0]) || !reflect.DeepEqual(g.Nodes[4:], before.Nodes[1:]) {
		t.Fatal("changed original")
	}
	if err = g.AddSweep(g.Nodes[4].ID, NewSweep("px", Sampling{})); err != nil {
		t.Fatal(err)
	}
	r, _, err := g.Compile()
	if err != nil || !slices.Equal(r.Steps[9].Inputs, []int{5, 4}) || r.Steps[8].Sampling.Resolution != "1080p" || r.CloudApproved {
		t.Fatal(r, err)
	}
	for _, axis := range []string{"Steps", "Seed", "Motion", "s", "px", "CFG"} {
		x := NewSweep(axis, Sampling{})
		if !x.Valid() || len(x.Labels()) != 3 {
			t.Fatal(x)
		}
	}
	before = g.Clone()
	for _, trial := range []Sweep{{}, NewSweep("s", Sampling{}), {Axis: "Steps", Seed: 1, Count: 5, Start: 1, Stride: 1}, {Axis: "CFG", Seed: 1, Count: 2, Start: 200, Stride: 3}} {
		if g.AddSweep(src, trial) == nil || !reflect.DeepEqual(g, before) {
			t.Fatal("non atomic", trial)
		}
	}
	if g.AddSweep(g.Nodes[4].ID, NewSweep("Seed", Sampling{})) == nil {
		t.Fatal("unsupported cloud seed")
	}
}

// A tablet can choose one candidate from the desktop's experiments for a
// final cut. Compiling that branch must not include the discarded trials.
func TestStoryboardCandidateToCut(t *testing.T) {
	base, err := Storyboard(`{"steps":[{"tool":"shot","text":"dawn"}],"clips":[{"frame":1,"motion":"rise"},{"frame":1,"motion":"pan"}],"order":[1,2]}`, []string{Soul, SeedanceFrame})
	if err != nil {
		t.Fatal(err)
	}
	original, join := base.Nodes[1].ID, base.Nodes[3].ID
	desktop, tablet := base.Clone(), base.Clone()
	if desktop.AddSweep(original, NewSweep("s", Sampling{})) != nil {
		t.Fatal("duration trials")
	}
	tablet.Nodes[2].Trim = Trim{Head: 200, Tail: 100}
	g, conflicts := MergeCanvas(base, desktop, tablet)
	if len(conflicts) != 0 {
		t.Fatal(conflicts)
	}
	winner := desktop.Selected
	if !g.Disconnect(original, join) || !g.Connect(winner, join) {
		t.Fatal("could not replace trial")
	}
	cut, err := g.Subgraph(join)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := cut.Compile()
	if err != nil || len(r.Steps) != 4 || r.Steps[1].Trim != tablet.Nodes[2].Trim || r.Steps[2].Sampling.Seconds != 8 || !slices.Equal(r.Steps[3].Inputs, []int{1, 2}) {
		t.Fatal(err, r)
	}
	if _, count, _ := r.CloudNodes(); count != 3 || r.CloudApproved {
		t.Fatal("unreviewed spend", count)
	}
}

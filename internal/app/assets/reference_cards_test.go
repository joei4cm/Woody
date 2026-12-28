package assets

import (
	"reflect"
	"strings"
	"testing"

	"woody/internal/link"
	"woody/internal/workflow"
)

func TestReferenceCardAtomic(t *testing.T) {
	var g workflow.Canvas
	g.Starter(2, "seaside")
	g.Image = "sdxl.safetensors"
	a, b := g.Nodes[0].ID, g.Nodes[1].ID
	g.Selected = a
	e := EditCue(g, false)
	e.targets[b] = workflow.Cue{}
	e.chosen = link.Output{ID: strings.Repeat("A", 26), Format: "png", Digest: strings.Repeat("a", 64), Size: 123}
	e.pinned = link.ReferenceCard{ID: e.chosen.ID, Revision: strings.Repeat("C", 26), Card: workflow.Cue{Name: "Ari", Description: "hair tied back"}}
	e.before = g.Clone()
	lib := CueLibrary{Items: []link.Output{e.chosen}, Cards: []link.ReferenceCard{e.pinned}, Album: &MaterialPanel{Selected: e.chosen, Picture: Scenes[0].Art}}
	for name, change := range map[string]func(*workflow.Canvas){
		"compact":      func(x *workflow.Canvas) { x.Nodes[1].Sampling.Compact = true },
		"cloud":        func(x *workflow.Canvas) { x.Image = workflow.Soul },
		"remote frame": func(x *workflow.Canvas) { x.Nodes[1].Frame = strings.Repeat("Z", 26) },
		"remote mask":  func(x *workflow.Canvas) { x.Nodes[1].Sampling.InvertMask() },
		"remote card": func(x *workflow.Canvas) {
			x.Nodes[1].Sampling.Continuity.Character = workflow.Cue{Name: "Ari", Description: "blue hair"}
		},
	} {
		x := g.Clone()
		change(&x)
		before := x.Clone()
		if e.applyImage(&x, lib) || !reflect.DeepEqual(before, x) {
			t.Fatal(name)
		}
	}
	stale := lib
	stale.Cards = nil
	if e.applyImage(&g, stale) {
		t.Fatal("revocation ignored")
	}
	g.Nodes[1].Text = "seaside, sun rising"
	if !e.applyImage(&g, lib) || g.Nodes[1].Text != "seaside, sun rising" || !g.Nodes[1].Sampling.UsesFrame() {
		t.Fatal("unrelated edit lost")
	}
}

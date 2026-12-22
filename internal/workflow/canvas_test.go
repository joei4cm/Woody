package workflow

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func canvasSample() Canvas {
	g := Canvas{Image: stillModel, Aspect: "9:16"}
	g.Starter(2, "sunrise")
	g.Nodes[1].Text = "sunset"
	g.SetModel(g.Nodes[2].ID, xtModel)
	g.SetModel(g.Nodes[3].ID, wanI2V)
	g.Nodes[3].Text = "pan"
	return g
}

func TestCanvasWireAndCompile(t *testing.T) {
	g := canvasSample()
	shot, other, v1, v2, join := g.Nodes[0].ID, g.Nodes[1].ID, g.Nodes[2].ID, g.Nodes[3].ID, g.Nodes[4].ID
	if g.Selected != shot || !g.ValidDraft() || g.Connect(join, shot) || g.Connect(v2, v1) || g.Connect(shot, join) || g.Connect(v1, join) || g.Connect(99, join) {
		t.Fatal("invalid edge or selection")
	}
	if !g.Disconnect(v1, join) || g.Disconnect(v1, join) || !g.ValidDraft() {
		t.Fatal("unfinished join should still be editable")
	}
	if _, id, err := g.Compile(); err == nil || id != join {
		t.Fatal("join needs two inputs", id, err)
	}
	if !g.Connect(v1, join) || !slices.Equal(g.Node(join).Inputs, []int{v2, v1}) {
		t.Fatal("playback order lost")
	}
	g.Move(other, -1)
	if g.Nodes[0].ID != other || g.Nodes[0].Y != 0 || g.Node(v2).Inputs[0] != other {
		t.Fatal("reordering a shot redirected a wire")
	}
	if !g.Connect(other, v1) || !slices.Equal(g.Node(v1).Inputs, []int{other}) {
		t.Fatal("connecting a second source should replace the first")
	}
	g.Node(shot).Sampling = Sampling{Steps: 18, Seed: 42, LoRA: "film.safetensors", LoRAWeight: 0.5}
	r, id, err := g.Compile()
	if err != nil || id != 0 || !r.Wired || r.Aspect != g.Aspect || r.Steps[1].Sampling != g.Node(shot).Sampling || r.Steps[2].Inputs[0] != 0 || !slices.Equal(r.Steps[4].Inputs, []int{3, 2}) {
		t.Fatal("wrong mapping", r, id, err)
	}
	if a, _, err := CanvasFromRoutine(r).Compile(); err != nil || !reflect.DeepEqual(a, r) {
		t.Fatal("routine lost state on recompile", err)
	}
}

func TestCanvasEditing(t *testing.T) {
	g := canvasSample()
	copyGraph := g.Clone()
	v, shot := g.Nodes[2].ID, g.Nodes[0].ID
	duplicate := g.Duplicate(v)
	g.Node(duplicate).Inputs[0] = g.Nodes[1].ID
	g.Node(shot).Text = "edited"
	if g.Node(v).Inputs[0] != shot || copyGraph.Node(shot).Text == "edited" {
		t.Fatal("shared draft or duplicate")
	}
	g.SetModel(v, wanT2V)
	if g.Connect(shot, v) || len(g.Node(v).Inputs) != 0 {
		t.Fatal("text model kept image input")
	}
	if _, bad, err := g.Compile(); err == nil || bad != v {
		t.Fatal("empty text model prompt", bad)
	}
	g.Node(v).Text = "mountains"
	g.Node(v).Sampling.Negative = "clouds"
	g.SetModel(v, xtModel)
	if g.Node(v).Text != "" || g.Node(v).Sampling.Negative != "" || !g.Connect(shot, v) {
		t.Fatal("SVD retained inactive settings")
	}
	g.Remove(shot)
	if len(g.Node(v).Inputs) != 0 || !g.ValidDraft() {
		t.Fatal("removed shot wire not detached")
	}
	g.Remove(v)
	if len(g.Nodes[len(g.Nodes)-1].Inputs) != 1 || len(copyGraph.Nodes[4].Inputs) != 2 {
		t.Fatal("removed video wire not detached, or clone changed")
	}
	g.Nodes[0].X = 280
	g.Layout()
	if g.Nodes[0].X != 0 || g.Nodes[1].X != 240 || g.Nodes[len(g.Nodes)-1].Y != 72 {
		t.Fatal("automatic layout failed")
	}
	for len(g.Nodes) > 0 {
		g.Remove(g.Nodes[0].ID)
	}
	if g.Selected != 0 || !g.ValidDraft() {
		t.Fatal("empty draft invalid")
	}
	if _, _, err := g.Compile(); err == nil {
		t.Fatal("empty draft compiled")
	}
}

func TestCanvasUntrustedDraft(t *testing.T) {
	for name, change := range map[string]func(*Canvas){
		"id":               func(g *Canvas) { g.Nodes[0].ID = g.Nodes[1].ID },
		"zero":             func(g *Canvas) { g.Nodes[1].ID = 0 },
		"selection":        func(g *Canvas) { g.Selected = 999 },
		"coordinate":       func(g *Canvas) { g.Nodes[1].X = float32(math.NaN()) },
		"zoom":             func(g *Canvas) { g.Nodes[1].Y = 1e9 },
		"text":             func(g *Canvas) { g.Nodes[0].Text = strings.Repeat("x", 8193) },
		"binary":           func(g *Canvas) { g.Nodes[0].Text = "a\x00b" },
		"invalid UTF-8":    func(g *Canvas) { g.Nodes[0].Text = "\xff" },
		"aspect":           func(g *Canvas) { g.Aspect = "custom" },
		"future step":      func(g *Canvas) { g.Nodes[2].Inputs = []int{g.Nodes[4].ID} },
		"cycle":            func(g *Canvas) { g.Nodes[1].Inputs = []int{g.Nodes[2].ID} },
		"multiple drivers": func(g *Canvas) { g.Nodes[2].Inputs = []int{1, 3} },
		"duplicate":        func(g *Canvas) { g.Nodes[4].Inputs = []int{2, 2} },
		"unknown":          func(g *Canvas) { g.Nodes[4].Tool = "run" },
		"path":             func(g *Canvas) { g.Image = "/tmp/checkpoint.safetensors" },
		"travel":           func(g *Canvas) { g.Nodes[2].Model = "../svd.safetensors" },
		"output":           func(g *Canvas) { g.Nodes[0].Frame = "private.png" },
		"sampling":         func(g *Canvas) { g.Nodes[0].Sampling.Steps = 999 },
		"guide": func(g *Canvas) {
			g.Nodes[0].Sampling.Control = "../control.safetensors"
			g.Nodes[0].Sampling.ControlWeight = 1
		},
		"join payload": func(g *Canvas) { g.Nodes[4].Text = "extra" },
		"order":        func(g *Canvas) { g.Nodes[1], g.Nodes[2] = g.Nodes[2], g.Nodes[1] },
		"md sampling":  func(g *Canvas) { g.Nodes[0].Tool = "md"; g.Nodes[0].Sampling.Seed = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			g := canvasSample()
			change(&g)
			if g.ValidDraft() {
				t.Fatal("invalid draft accepted")
			}
			if _, _, err := g.Compile(); err == nil {
				t.Fatal("invalid draft compiled")
			}
		})
	}
}

func TestCanvasDraftLimits(t *testing.T) {
	g := Canvas{}
	for range MaxIdeas {
		g.Add("md")
		g.Add("video")
	}
	if g.Add("shot") != 0 || g.Add("video") != 0 || g.Add("join") == 0 || g.Add("join") != 0 || g.Add("unknown") != 0 || !g.ValidDraft() {
		t.Fatal("wrong per-column limits")
	}
	g.Nodes[0].Text = strings.Repeat("x", 48000)
	g.Nodes[1].Text = "x"
	if g.ValidDraft() {
		t.Fatal("excessive combined prompts")
	}
	g = Canvas{}
	id := g.Add("ics")
	g.Node(id).Text = "tomorrow"
	if !g.ValidDraft() {
		t.Fatal("incomplete calendar should remain editable")
	}
	if _, bad, err := g.Compile(); err == nil || bad != id {
		t.Fatal("bad calendar not identified")
	}
	g.Node(id).Text = "2026-11-11 09:00-10:00 Launch"
	if _, _, err := g.Compile(); err != nil {
		t.Fatal(err)
	}
}

func TestCanvasGrantIsolation(t *testing.T) {
	g := canvasSample()
	g.Nodes[0].Sampling = Sampling{Control: "depth.safetensors", ControlWeight: 1}
	if _, bad, err := g.Compile(); err == nil || bad != g.Nodes[0].ID || !g.ValidDraft() {
		t.Fatal("missing frame must be resolved before running")
	}
	g.Nodes[0].Frame = strings.Repeat("A", 26)
	r, _, err := g.Compile()
	if err != nil || r.Steps[0].Reference != (Reference{}) {
		t.Fatal("must leave reference resolution to host")
	}
	r.Recipient, r.Project, r.Title = "private grant", "private project", "private title"
	r.Steps[0].Reference = Reference{Name: "private frame", Digest: "private hash"}
	r.Steps[0].Output = "private file"
	r.Steps[0].Pending = &Job{ID: "private job"}
	draft := CanvasFromRoutine(r)
	b, err := json.Marshal(draft)
	if err != nil || !draft.ValidDraft() || len(draft.Nodes) != 5 || draft.Nodes[0].Frame != "" || strings.Contains(string(b), "private") {
		t.Fatal("leaked execution data or lost draft", string(b), err)
	}
}

func TestCanvasIncompleteDraftRoundTrip(t *testing.T) {
	p := Proposal{Steps: []Idea{{Tool: "shot"}, {Tool: "md", Text: "notes"}, {Tool: "shot", Text: "sky"}}}
	for _, cut := range [][]int{nil, {}, {1}, {1, 0}} {
		b := Board{Clips: []Clip{{Source: 2}, {Source: -1, Model: wanT2V}}, Cut: cut}
		g := CanvasFromDraft(p, b)
		if !g.ValidDraft() {
			t.Fatal("unfinished graph rejected", g)
		}
		p2, b2 := g.Draft()
		if !reflect.DeepEqual(p, p2) || !reflect.DeepEqual(b, b2) {
			t.Fatal("incomplete graph lost data", p2, b2)
		}
	}
}

func TestCanvasImportedIDs(t *testing.T) {
	g := Canvas{Nodes: []CanvasNode{{ID: math.MaxInt32, Tool: "shot", Text: "one"}}, Image: stillModel}
	id := g.Add("video")
	g.SetModel(id, xtModel)
	if id <= 0 || !g.ValidDraft() || g.Node(id).Inputs[0] != math.MaxInt32 {
		t.Fatal("sparse graph broke insertion", g)
	}
	g.Node(id).Inputs[0] = 999
	if p, b := g.Draft(); len(p.Steps) != 0 || len(b.Clips) != 0 {
		t.Fatal("dangling link resolved to first node")
	}
}

func TestCanvasEarlyJournal(t *testing.T) {
	p := Proposal{Steps: []Idea{{Tool: "shot", Text: "A"}, {Tool: "shot", Text: "B"}}}
	r, err := p.Compile(stillModel, xtModel, true)
	if err != nil {
		t.Fatal(err)
	}
	g := CanvasFromRoutine(r)
	result, _, err := g.Compile()
	if err != nil || result.Steps[3].Inputs[0] != 1 || result.Steps[2].Inputs[0] != 0 || !slices.Equal(result.Steps[4].Inputs, []int{2, 3}) {
		t.Fatal("legacy source order changed", err, result)
	}
}

func TestCanvasMask(t *testing.T) {
	g := canvasSample()
	n := &g.Nodes[0]
	n.Frame = strings.Repeat("A", 26)
	var mask Mask
	mask.Paint(64, 64, 10, 10, false)
	n.Sampling = Sampling{Mask: mask.Encode(), Denoise: 0.7}
	r, _, err := g.Compile()
	if err != nil || r.Steps[0].Sampling != n.Sampling {
		t.Fatal("inpainting settings lost", err)
	}
	n.Sampling.Mask = "broken"
	if g.ValidDraft() {
		t.Fatal("malformed inpainting mask accepted")
	}
}

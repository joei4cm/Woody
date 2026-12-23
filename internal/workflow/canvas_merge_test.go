package workflow

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCanvasMergeFields(t *testing.T) {
	b := canvasSample()
	l, r := b.Clone(), b.Clone()
	a, c, clip := b.Nodes[0].ID, b.Nodes[1].ID, b.Nodes[2].ID
	r.Selected = c
	r.Node(a).X += 0.005
	if !EqualContent(r, b) {
		t.Fatal("selection and grid rounding are not edits")
	}
	l.Node(a).Text = "mountain"
	l.Node(a).Sampling.Seed = 42
	l.Node(a).X += 100
	l.Selected = clip
	r.Node(a).Sampling.Steps = 20
	r.Node(a).Sampling.Negative = "haze"
	r.Node(c).Text = "ocean"
	r.Connect(c, clip)
	r.Selected = c
	if EqualContent(b, r) {
		t.Fatal("lost evidence of remote change")
	}
	g, bad := MergeCanvas(b, l, r)
	if len(bad) != 0 || g.Selected != clip || g.Node(a).Text != "mountain" || g.Node(a).X != 100 || g.Node(a).Sampling != (Sampling{Steps: 20, Seed: 42, Negative: "haze"}) || g.Node(c).Text != "ocean" || !slices.Equal(g.Node(clip).Inputs, []int{c}) {
		t.Fatal("fields or selection lost", g, bad)
	}
	v, conflicts := MergeCanvas(b, r, l)
	if !EqualContent(g, v) || v.Selected != c || len(conflicts) > 0 {
		t.Fatal("editors did not converge", v, conflicts)
	}
	g.Node(clip).Inputs[0] = 0
	if r.Node(clip).Inputs[0] != c || l.Node(clip).Inputs[0] != a || b.Node(clip).Inputs[0] != a {
		t.Fatal("output shares inputs with snapshots")
	}

	l.Aspect = "1:1"
	r.Aspect = ""
	r.Node(a).Text = "valley"
	r.Node(a).Sampling.Seed = 77
	r.Node(a).X = 200
	g, bad = MergeCanvas(b, l, r)
	if !slices.Equal(bad, []int{0, a}) || g.Aspect != l.Aspect || g.Node(a).Text != "mountain" || g.Node(a).Sampling.Seed != 42 || g.Node(a).X != 100 || g.Node(a).Sampling.Steps != 20 || g.Node(c).Text != "ocean" {
		t.Fatal("conflict lost local or unrelated remote fields", g, bad)
	}
}

func TestCanvasMergeParallelInserts(t *testing.T) {
	b := Canvas{}
	// Both editors added an independent, connected pair in the first slot.
	pair := func(shot, clip int) Canvas {
		return Canvas{Selected: clip, Nodes: []CanvasNode{
			{ID: shot, Tool: "shot"},
			{ID: clip, Tool: "video", X: 240, Inputs: []int{shot}},
		}}
	}
	const a, v, c, w = 1, 3, math.MaxInt32, 2
	l, r := pair(a, v), pair(c, w)
	g, bad := MergeCanvas(b, l, r)
	rev, conflicts := MergeCanvas(b, r, l)
	if len(bad)+len(conflicts) != 0 || !EqualContent(g, rev) || len(g.Nodes) != 4 || g.Node(v).Inputs[0] != a || g.Node(w).Inputs[0] != c || samePosition(*g.Node(a), *g.Node(c)) || samePosition(*g.Node(v), *g.Node(w)) {
		t.Fatal("parallel insert identity/order/geometry", g, bad, conflicts)
	}
	reack, bad := MergeCanvas(b, l, l.Clone())
	if len(bad) != 0 || !EqualContent(l, reack) {
		t.Fatal("lost acknowledgement duplicated insert")
	}
	r = l.Clone()
	r.Nodes[0].Text = "different insertion"
	got, bad := MergeCanvas(b, l, r)
	if !slices.Contains(bad, a) || !EqualContent(got, l) {
		t.Fatal("ID collision retargeted wires")
	}
}

func TestCanvasMergeDeletesAndWiring(t *testing.T) {
	b := canvasSample()
	a, c, clip := b.Nodes[0].ID, b.Nodes[1].ID, b.Nodes[2].ID
	l, r := b.Clone(), b.Clone()
	r.Remove(a)
	l.Node(c).Text = "fresh"
	g, bad := MergeCanvas(b, l, r)
	if len(bad) != 0 || g.Node(a) != nil || g.Node(c).Text != "fresh" || len(g.Node(clip).Inputs) != 0 || !g.ValidDraft() {
		t.Fatal("independent delete", g, bad)
	}
	l.Node(a).Text = "edit the deleted shot"
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, a) || g.Node(a) == nil || !slices.Equal(g.Node(clip).Inputs, []int{a}) {
		t.Fatal("delete/edit lost the local shot or wire", g, bad)
	}
	g, bad = MergeCanvas(b, r, l)
	if !slices.Contains(bad, a) || g.Node(a) != nil || len(g.Node(clip).Inputs) != 0 || g.Node(c).Text != "fresh" {
		t.Fatal("edit/delete resurrected the shot", g, bad)
	}
	l = b.Clone()
	v := l.Add("video")
	l.Connect(a, v)
	g, bad = MergeCanvas(b, r, l)
	if !slices.Contains(bad, a) || !g.ValidDraft() || g.Node(a) != nil || len(g.Node(v).Inputs) > 0 {
		t.Fatal("delete vs new downstream wire", g, bad)
	}
	l = b.Clone()
	r = b.Clone()
	l.Disconnect(a, clip)
	r.Connect(c, clip)
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, clip) || len(g.Node(clip).Inputs) > 0 {
		t.Fatal("wire conflict", g, bad)
	}
}

func TestCanvasMergeOrderAndCut(t *testing.T) {
	b := Canvas{}
	b.Starter(4, "")
	a, c, d, e := b.Nodes[0].ID, b.Nodes[1].ID, b.Nodes[2].ID, b.Nodes[3].ID
	v, w, x, y, j := b.Nodes[4].ID, b.Nodes[5].ID, b.Nodes[6].ID, b.Nodes[7].ID, b.Nodes[8].ID
	l, r := b.Clone(), b.Clone()
	l.Move(a, 1)
	r.Move(e, -1)
	l.Node(j).Inputs = []int{w, v, x, y}
	r.Node(j).Inputs = []int{v, w, y, x}
	g, bad := MergeCanvas(b, l, r)
	if len(bad) != 0 || !slices.Equal(columnIDs(g, 0), []int{c, a, e, d}) || !slices.Equal(g.Node(j).Inputs, []int{w, v, y, x}) || g.Node(v).Inputs[0] != a {
		t.Fatal("independent reorders", g, bad)
	}
	r.Node(j).Inputs = []int{v, x, w, y}
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, j) || !slices.Equal(g.Node(j).Inputs, l.Node(j).Inputs) {
		t.Fatal("incompatible playback order", g, bad)
	}
	l = b.Clone()
	r = b.Clone()
	l.Disconnect(v, j)
	r.Disconnect(y, j)
	g, bad = MergeCanvas(b, l, r)
	if len(bad) != 0 || !slices.Equal(g.Node(j).Inputs, []int{w, x}) {
		t.Fatal("independent disconnections", g, bad)
	}
}

func TestCanvasMergeClipRemoval(t *testing.T) {
	b := canvasSample()
	v, w, j := b.Nodes[2].ID, b.Nodes[3].ID, b.Nodes[4].ID
	l, r := b.Clone(), b.Clone()
	l.Node(v).Sampling.Steps = 18
	r.Remove(v)
	r.Disconnect(w, j)
	g, bad := MergeCanvas(b, l, r)
	if !slices.Contains(bad, v) || !slices.Equal(g.Node(j).Inputs, []int{v}) {
		t.Fatal("retaining edited clip must not restore unrelated disconnected edge", g, bad)
	}
}

func TestCanvasMergeBrush(t *testing.T) {
	b := canvasSample()
	id := b.Nodes[0].ID
	b.Node(id).Frame = strings.Repeat("A", 26)
	paint := func(g *Canvas, m Mask) { g.Node(id).Sampling = Sampling{Denoise: .7, Mask: m.Encode()} }
	var initial Mask
	initial.Paint(20, 10, 2, 2, false)
	initial.Paint(40, 10, 2, 2, false)
	paint(&b, initial)
	l, r := b.Clone(), b.Clone()
	a, c := initial, initial
	a.Paint(20, 10, 2, 2, true)
	a.Paint(30, 10, 2, 2, false)
	c.Paint(60, 10, 2, 2, false)
	paint(&l, a)
	paint(&r, c)
	g, bad := MergeCanvas(b, l, r)
	m, ok := DecodeMask(g.Node(id).Sampling.Mask)
	if len(bad) != 0 || !ok || m.At(20, 10) || !m.At(30, 10) || !m.At(40, 10) || !m.At(60, 10) {
		t.Fatal("strokes and erasures did not merge", bad)
	}
	l.Node(id).Sampling = Sampling{}
	g, bad = MergeCanvas(b, l, r)
	m, ok = DecodeMask(g.Node(id).Sampling.Mask)
	if len(bad) != 0 || !ok || m.At(20, 10) || m.At(40, 10) || !m.At(60, 10) || g.Node(id).Sampling.Denoise != .7 {
		t.Fatal("clear raced with painting", bad)
	}
	paint(&l, a)
	r.Node(id).Frame = strings.Repeat("B", 26)
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, id) || g.Node(id).Frame != l.Node(id).Frame || g.Node(id).Sampling != l.Node(id).Sampling {
		t.Fatal("paint was applied to a different frame")
	}
}

func TestCanvasMergeBounds(t *testing.T) {
	b := Canvas{}
	for range MaxIdeas - 1 {
		b.Add("md")
	}
	l, r := b.Clone(), b.Clone()
	l.Add("ics")
	r.Add("md")
	g, bad := MergeCanvas(b, l, r)
	if len(bad) == 0 || !g.ValidDraft() || !EqualContent(g, l) {
		t.Fatal("column overflow not blocked")
	}
	r.Nodes[0].Y = float32(math.NaN())
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, 0) || !g.ValidDraft() || !EqualContent(g, l) {
		t.Fatal("invalid remote accepted")
	}
	b = canvasSample()
	v, c := b.Nodes[2].ID, b.Nodes[1].ID
	b.Nodes[2].Inputs = nil
	l, r = b.Clone(), b.Clone()
	l.SetModel(v, wanT2V)
	r.Connect(c, v)
	g, bad = MergeCanvas(b, l, r)
	if !slices.Contains(bad, v) || !g.ValidDraft() || !EqualContent(g, l) {
		t.Fatal("text-only model cannot receive wire")
	}
}

func TestCanvasMergeConvergence(t *testing.T) {
	b := canvasSample()
	changes := []func(*Canvas){
		func(g *Canvas) {},
		func(g *Canvas) { g.Nodes[0].X += 33 },
		func(g *Canvas) { g.Nodes[0].Text = "write" },
		func(g *Canvas) { g.Move(g.Nodes[0].ID, 1) },
		func(g *Canvas) { g.Remove(g.Nodes[0].ID) },
		func(g *Canvas) { g.Remove(g.Nodes[2].ID) },
		func(g *Canvas) { g.Remove(g.Nodes[4].ID) },
		func(g *Canvas) { g.Connect(g.Nodes[1].ID, g.Nodes[2].ID) },
		func(g *Canvas) { g.Disconnect(g.Nodes[0].ID, g.Nodes[2].ID) },
		func(g *Canvas) { g.Node(g.Nodes[4].ID).Inputs = []int{g.Nodes[3].ID, g.Nodes[2].ID} },
		func(g *Canvas) { g.Add("video") },
		func(g *Canvas) { g.Add("shot") },
		func(g *Canvas) { g.Duplicate(g.Nodes[2].ID) },
		func(g *Canvas) { g.Starter(1, "new") },
	}
	for i, one := range changes {
		for j, two := range changes {
			l, r := b.Clone(), b.Clone()
			one(&l)
			two(&r)
			original, first, second := b.Clone(), l.Clone(), r.Clone()
			a, x := MergeCanvas(b, l, r)
			c, y := MergeCanvas(b, r, l)
			if !a.ValidDraft() || !c.ValidDraft() || (len(x) == 0) != (len(y) == 0) || len(x) == 0 && !EqualContent(a, c) {
				t.Fatalf("edits %d/%d do not converge: %v %v", i, j, x, y)
			}
			if i == 0 && (len(x) != 0 || !EqualContent(a, r)) {
				t.Fatalf("one-sided edit %d was lost", j)
			}
			if !reflect.DeepEqual(b, original) || !reflect.DeepEqual(l, first) || !reflect.DeepEqual(r, second) {
				t.Fatal("modified caller's immutable snapshots")
			}
		}
	}
}

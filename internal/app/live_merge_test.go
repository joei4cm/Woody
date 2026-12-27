package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"slices"
	"testing"

	"woody/internal/link"
	"woody/internal/workflow"
)

func makeFork(t *testing.T, c link.Client, origin link.LiveCanvas) link.LiveCanvas {
	t.Helper()
	if err := collabAction(t, c, origin, "branch", origin.Version, 0, "Variant", false); err != nil {
		t.Fatal(err)
	}
	boards := fetchWork(t, c).Work.Studio.Boards
	v := boards[len(boards)-1]
	if v.OriginID != origin.ID || v.Comparison != nil {
		t.Fatal("missing relationship or leaked comparison")
	}
	return pullLive(t, c, link.CanvasSync{ID: v.ID})
}

func compareFork(t *testing.T, c link.Client, v link.LiveCanvas) *link.CanvasComparison {
	t.Helper()
	pair := pullLive(t, c, link.CanvasSync{ID: v.ID, Version: v.Version, Compare: true}).Comparison
	if pair == nil || pair.BranchID != v.ID {
		t.Fatal("comparison missing")
	}
	return pair
}

func TestLiveMergeConflicts(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	a, b := g.Add("md"), g.Add("md")
	g.Node(a).Text = "deleted historical prompt"
	g.Node(b).Text = "base"
	q := liveFixture(t, m, g, 1)
	old := pullLive(t, c, q)
	fork := makeFork(t, c, old)
	set := func(v link.LiveCanvas, x, y string, dx float32) link.LiveCanvas {
		copy := v.Slot.Graph.Clone()
		copy.Node(a).Text, copy.Node(b).Text = x, y
		copy.Node(a).X += dx
		return pullLive(t, c, link.CanvasSync{ID: v.ID, Version: v.Version, Graph: &copy})
	}
	parent := set(old, "origin A", "origin B", 63)
	fork = set(fork, "branch A", "branch B", 0)
	c1 := compareFork(t, c, fork)
	if !c1.HasBase || c1.Blocked || len(c1.Conflicts) != 2 {
		t.Fatal("not both conflicts", c1.Conflicts)
	}
	wire, _ := json.Marshal(c1)
	if bytes.Contains(wire, []byte("deleted historical prompt")) {
		t.Fatal("historical content leaked")
	}
	send := func(o link.Operation) error { return c.Send(t.Context(), studioCommand(t, c, o)) }
	for _, bad := range []map[int]bool{nil, {a: true}, {a: true, b: true, 0: true}, {b: true, 0: true}} {
		if send(c1.Operation(bad)) == nil {
			t.Fatal("missing or forged decisions", bad)
		}
	}
	pick := map[int]bool{a: true, b: false}
	proposed, ok := c1.Result(pick)
	if !ok || proposed.Node(a).Text != "branch A" || proposed.Node(b).Text != "origin B" || proposed.Node(a).X != parent.Slot.Graph.Node(a).X {
		t.Fatal("field-level preview dropped a compatible change")
	}
	op := c1.Operation(pick)
	fake := op
	fake.Canvas = old.Slot
	if send(fake) == nil {
		t.Fatal("client graph injection")
	}
	if err := send(op); err != nil {
		t.Fatal(err)
	}
	if send(op) == nil {
		t.Fatal("replay accepted")
	}
	merged := pullLive(t, c, link.CanvasSync{ID: q.ID, History: true})
	if !workflow.EqualContent(merged.Slot.Graph, proposed) || merged.History[0].Version != parent.Version || merged.Version == parent.Version || merged.Submitted {
		t.Fatal("not reversible or preview differs from commit")
	}
	unchanged := pullLive(t, c, link.CanvasSync{ID: fork.ID})
	if fork.Version != unchanged.Version || !workflow.EqualContent(fork.Slot.Graph, unchanged.Slot.Graph) {
		t.Fatal("merge mutated branch")
	}
	// Rejected fields must not be offered again on an unrelated branch edit.
	reopenPool(t, m)
	set(merged, "later origin", "origin B", 0)
	move := fork.Slot.Graph.Clone()
	move.Node(b).Y += 100
	fork = pullLive(t, c, link.CanvasSync{ID: fork.ID, Version: fork.Version, Graph: &move})
	pair := compareFork(t, c, fork)
	value, ok := pair.Result(nil)
	if !ok || value.Node(a).Text != "later origin" || value.Node(b).Text != "origin B" || value.Node(b).Y != move.Node(b).Y {
		t.Fatal("repeated merge lost baseline", pair.Conflicts)
	}
	if err := send(pair.Operation(nil)); err != nil {
		t.Fatal(err)
	}
	if !workflow.EqualContent(pullLive(t, c, q).Slot.Graph, value) {
		t.Fatal("repeat merge inconsistent")
	}
	// A new edit to a previously rejected field still needs a decision.
	fork = set(fork, "branch A", "new branch edit", 0)
	latest := compareFork(t, c, fork)
	if !slices.Equal(latest.Conflicts, []int{b}) {
		t.Fatal("silent overwrite of earlier resolution")
	}
	if err := send(latest.Operation(map[int]bool{b: true})); err != nil {
		t.Fatal(err)
	}
	if pullLive(t, c, q).Slot.Graph.Node(b).Text != "new branch edit" {
		t.Fatal("new decision not applied")
	}
}

func TestLiveMergeGuards(t *testing.T) {
	m := workspaceModel(t)
	c, guest := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "start"
	q := liveFixture(t, m, g, 1)
	root := pullLive(t, c, q)
	branch := makeFork(t, c, root)
	branch = boardEdit(t, c, branch, "change")
	send := func(o link.Operation) error { return c.Send(t.Context(), studioCommand(t, c, o)) }
	first := compareFork(t, c, branch)
	branch = boardEdit(t, c, branch, "change again")
	if send(first.Operation(nil)) == nil {
		t.Fatal("branch moved")
	}
	second := compareFork(t, c, branch)
	parent := boardEdit(t, c, root, "parent")
	if send(second.Operation(nil)) == nil {
		t.Fatal("parent moved")
	}
	m.mu.Lock()
	err := m.selectLive(branch.ID)
	if err == nil {
		err = m.setLiveMember(m.sharing.host.Devices()[1], true)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	hidden := pullLive(t, guest, link.CanvasSync{ID: branch.ID})
	if hidden.OriginID != "" || hidden.Origin != "" {
		t.Fatal("origin disclosed")
	}
	req := link.CanvasSync{ID: branch.ID, Version: branch.Version, Compare: true}
	if _, err := guest.SyncCanvas(t.Context(), req); err == nil {
		t.Fatal("comparison without both grants")
	}
	pair := compareFork(t, c, branch)
	op := pair.Operation(map[int]bool{g.Nodes[0].ID: true})
	if guest.Send(t.Context(), studioCommand(t, guest, op)) == nil {
		t.Fatal("merged without parent grant")
	}
	req.Graph = &g
	if _, err := c.SyncCanvas(t.Context(), req); err == nil {
		t.Fatal("comparison accepted a write")
	}
	m.mu.Lock()
	l := &m.sharing.live
	l.dropBase(m.liveRoom().ForkBase)
	m.mu.Unlock()
	if compareFork(t, c, branch).HasBase || send(op) == nil {
		t.Fatal("missing base did not fail closed")
	}
	if after := pullLive(t, c, q); after.Version != parent.Version {
		t.Fatal("failed merge mutated origin")
	}
}

func TestLiveMergeHistoryExpiry(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "old"
	g.Add("md")
	q := liveFixture(t, m, g, 1)
	parent := pullLive(t, c, q)
	child := makeFork(t, c, parent)
	for i := 0; i <= maxLiveHistory; i++ {
		parent = boardEdit(t, c, parent, fmt.Sprint(i))
	}
	updated := child.Slot.Graph.Clone()
	updated.Nodes[1].Text = "branch"
	child = pullLive(t, c, link.CanvasSync{ID: child.ID, Version: child.Version, Graph: &updated})
	reopenPool(t, m)
	pair := compareFork(t, c, child)
	result, ok := pair.Result(nil)
	if !ok || result.Nodes[0].Text != parent.Slot.Graph.Nodes[0].Text || result.Nodes[1].Text != "branch" {
		t.Fatal("rolling eviction lost fork")
	}
}

func TestLiveMergeReferences(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var raw bytes.Buffer
	if err = png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var g workflow.Canvas
	g.Add("shot")
	g.Image = "sdxl.safetensors"
	q := liveFixture(t, m, g, 1)
	parent := pullLive(t, c, q)
	branch := makeFork(t, c, parent)
	m.mu.Lock()
	err = m.writeLive(branch.ID, branch.Version, g, map[int]workflow.Reference{0: ref})
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	branch = pullLive(t, c, link.CanvasSync{ID: branch.ID})
	pair := compareFork(t, c, branch)
	expect, ok := pair.Result(nil)
	if !ok || expect.Nodes[0].Frame == branch.Slot.Graph.Nodes[0].Frame || expect.Nodes[0].Frame == "" {
		t.Fatal("scoped frame was not translated")
	}
	if err = dir.WriteFile(ref.Name, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if c.Send(t.Context(), studioCommand(t, c, pair.Operation(nil))) == nil || pullLive(t, c, q).Version != parent.Version {
		t.Fatal("merged modified input")
	}
	if err = dir.WriteFile(ref.Name, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err = c.Send(t.Context(), studioCommand(t, c, pair.Operation(nil))); err != nil {
		t.Fatal(err)
	}
	after := pullLive(t, c, q)
	if !workflow.EqualContent(expect, after.Slot.Graph) || len(after.Items) != 1 || c.FetchOutput(t.Context(), after.Items[0], io.Discard, nil) != nil {
		t.Fatal("merged frame unavailable")
	}
	if pair = compareFork(t, c, branch); len(pair.Conflicts) > 0 || !slices.Equal(pair.Origin.Nodes[0].Inputs, pair.Branch.Nodes[0].Inputs) || !workflow.EqualContent(pair.Origin, pair.Branch) {
		t.Fatal("spurious conflicts for same frame")
	}
}

func TestLiveMergeIndependentDeletions(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	a, b := g.Add("md"), g.Add("md")
	g.Node(a).Text = "a"
	g.Node(b).Text = "b"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, c, q)
	fork := makeFork(t, c, v)
	left, right := g.Clone(), g.Clone()
	left.Remove(a)
	left.Node(b).Text = "updated b"
	right.Remove(b)
	right.Node(a).Text = "updated a"
	pullLive(t, c, link.CanvasSync{ID: v.ID, Version: v.Version, Graph: &left})
	fork = pullLive(t, c, link.CanvasSync{ID: fork.ID, Version: fork.Version, Graph: &right})
	pair := compareFork(t, c, fork)
	choices := map[int]bool{a: true, b: false}
	merged, ok := pair.Result(choices)
	if !ok || len(merged.Nodes) != 2 || merged.Node(a).Text != "updated a" || merged.Node(b).Text != "updated b" {
		t.Fatal("lost independent edit", pair.Conflicts, merged)
	}
	if err := c.Send(t.Context(), studioCommand(t, c, pair.Operation(choices))); err != nil {
		t.Fatal(err)
	}
	if !workflow.EqualContent(pullLive(t, c, q).Slot.Graph, merged) {
		t.Fatal("preview mismatch")
	}
}

package app

import (
	"bytes"
	"image"
	"image/png"
	"slices"
	"sync"
	"testing"

	"woody/internal/link"
	"woody/internal/workflow"
)

func partialOp(v link.LiveCanvas, target int) link.Operation {
	return link.Operation{Mode: "canvas-live-partial", Peer: v.ID, Target: v.Version, CanvasNode: target}
}

func TestLivePartialAdmission(t *testing.T) {
	m := workspaceModel(t)
	phone, pad := trustedPair(t, m, true), trustedPair(t, m, true)
	other := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "unrelated"
	node := g.Add("md")
	g.Node(node).Text = "selected"
	unfinished := g.Add("shot")
	q := liveFixture(t, m, g, 2)
	v := pullLive(t, phone, q)
	reject := func(c link.Client, op link.Operation) {
		t.Helper()
		if err := c.Send(t.Context(), studioCommand(t, c, op)); err == nil {
			t.Fatal("accepted invalid branch", op.Mode, op.CanvasNode)
		}
	}
	op := partialOp(v, node)
	reject(other, op)
	reject(phone, partialOp(v, 0))
	reject(phone, partialOp(v, -1))
	reject(phone, partialOp(v, unfinished))
	bad := op
	bad.Mode = "canvas-live-run"
	reject(phone, bad)
	bad = op
	bad.Canvas = v.Slot
	reject(phone, bad)
	cmd := studioCommand(t, phone, op)
	if err := phone.Send(t.Context(), link.Command{Op: cmd.Op}); err == nil {
		t.Fatal("accepted a branch without its receipt")
	}
	current := boardEdit(t, pad, v, "changed after preview")
	reject(phone, op)
	if len(current.Runs) != 0 || current.Submitted {
		t.Fatal("failed confirmation consumed a reservation")
	}
	// Concurrent confirmations from two real grants admit one paid operation.
	op = partialOp(current, node)
	var wg sync.WaitGroup
	var errs [2]error
	cmds := [...]link.Command{studioCommand(t, phone, op), studioCommand(t, pad, op)}
	for i, c := range []link.Client{phone, pad} {
		wg.Go(func() { errs[i] = c.Send(t.Context(), cmds[i]) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatal("expected one winner", errs)
	}
	run := finishedPlan(t, m)
	if run.ID == current.Version || len(run.Steps) != 1 || run.Steps[0].Text != "selected" {
		t.Fatal("wrong branch executed")
	}
	for i, c := range []link.Client{phone, pad} {
		want := 0
		if errs[i] == nil {
			want = 1
		}
		if len(fetchWork(t, c).Work.Studio.Items) != want {
			t.Fatal("result delivered to the wrong editor")
		}
	}
	q.Version = current.Version
	lite := pullLive(t, phone, q)
	if lite.Submitted || lite.Slot != nil || !slices.Equal(lite.Runs, []int{node}) {
		t.Fatal("branch did not publish its own lightweight guard")
	}
	next := reopenPool(t, m)
	reject(phone, op)
	next.mu.Lock()
	defer next.mu.Unlock()
	if !next.partialSubmitted(v.ID, current.Version, node) || next.markPartialSubmitted(v.ID, current.Version, node, true) == nil {
		t.Fatal("desktop lost the mobile reservation on restart")
	}
}

func TestLivePartialIndependentReservations(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	a, b := g.Add("md"), g.Add("md")
	g.Node(a).Text, g.Node(b).Text = "first", "second"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	send := func(op link.Operation) error {
		t.Helper()
		return phone.Send(t.Context(), studioCommand(t, phone, op))
	}
	first := partialOp(v, a)
	if err := send(first); err != nil {
		t.Fatal(err)
	}
	one := finishedPlan(t, m)
	if err := boardAction(t, phone, v, "run", ""); err != nil {
		t.Fatal(err)
	}
	full := finishedPlan(t, m)
	if err := send(partialOp(v, b)); err != nil {
		t.Fatal(err)
	}
	two := finishedPlan(t, m)
	if full.ID != v.Version || full.ID == one.ID || full.ID == two.ID || one.ID == two.ID || len(full.Steps) != 2 || len(two.Steps) != 1 || two.Steps[0].Text != "second" {
		t.Fatal("branch and full task IDs collided")
	}
	if err := boardAction(t, phone, v, "rename", "Renamed"); err != nil {
		t.Fatal(err)
	}
	renamed := pullLive(t, phone, q)
	if !renamed.Submitted || !slices.Equal(renamed.Runs, []int{a, b}) || send(partialOp(renamed, b)) == nil {
		t.Fatal("renaming rearmed execution")
	}
	edited := boardEdit(t, phone, renamed, "new revision")
	if edited.Submitted || len(edited.Runs) > 0 {
		t.Fatal("content edit retained an older guard")
	}
	m.mu.Lock()
	err := m.markPartialSubmitted(edited.ID, edited.Version, a, true)
	m.mu.Unlock()
	if err != nil || send(partialOp(edited, a)) == nil {
		t.Fatal("phone ignored a desktop reservation", err)
	}
	if err = boardAction(t, phone, edited, "restore", renamed.Version); err != nil {
		t.Fatal(err)
	}
	if restored := pullLive(t, phone, q); restored.Submitted || len(restored.Runs) > 0 {
		t.Fatal("restored draft inherited execution state")
	}
}

func TestLivePartialJournalFailure(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	a := g.Add("md")
	g.Node(a).Text = "retry once"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	op := partialOp(v, a)
	// Make the actual journal rename fail after reserving the target. Board
	// persistence remains writable so the reservation can be rolled back.
	m.mu.Lock()
	m.loadDirector()
	root, err := m.directorRoot()
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.Mkdir("plans.json", 0700); err != nil {
		t.Fatal(err)
	}
	if err = phone.Send(t.Context(), studioCommand(t, phone, op)); err == nil {
		t.Fatal("admitted a task without saving the journal")
	}
	if err = root.Remove("plans.json"); err != nil {
		t.Fatal(err)
	}
	next := reopenPool(t, m)
	if len(pullLive(t, phone, q).Runs) != 0 {
		t.Fatal("failed submission left a durable reservation")
	}
	if err = phone.Send(t.Context(), studioCommand(t, phone, op)); err != nil {
		t.Fatal(err)
	}
	finishedPlan(t, next)
}

func TestLivePartialRemapsReference(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	g.Add("md") // Incomplete and excluded. Shot moves from index 1 to 0.
	shot := g.Add("shot")
	g.Node(shot).Text = "sunrise"
	g.Node(shot).Sampling = workflow.Sampling{Control: "line.safetensors", ControlWeight: 1}
	clip := g.Add("video")
	g.SetModel(clip, "svd_xt.safetensors")
	m.mu.Lock()
	m.loadDirector()
	m.director.GPUHold = true
	dev := m.sharing.host.Devices()[0]
	s := m.studioFor(dev)
	s.models = []string{g.Image, g.Node(clip).Model}
	err = m.createLive(g, map[int]workflow.Reference{1: ref})
	if err == nil {
		err = m.setLiveMember(dev, true)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	op := partialOp(fetchWork(t, phone).Work.Studio.Boards[0], clip)
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err == nil {
		t.Fatal("accepted an unscanned upstream control model")
	}
	m.mu.Lock()
	s.controls = []string{g.Node(shot).Sampling.Control}
	m.mu.Unlock()
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.director.Tasks) != 1 {
		t.Fatal("expected a single held GPU job")
	}
	steps := m.director.Tasks[0].Steps
	if len(steps) != 2 || steps[0].Reference != ref || !slices.Equal(steps[1].Inputs, []int{0}) {
		t.Fatal("upstream reference or input ordinal lost")
	}
}

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"sync"
	"testing"
	"woody/internal/link"
	"woody/internal/workflow"
)

func liveFixture(t *testing.T, m *Model, g workflow.Canvas, count int) link.CanvasSync {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.createLive(g, nil); err != nil {
		t.Fatal(err)
	}
	for _, dev := range m.sharing.host.Devices()[:count] {
		if err := m.setLiveMember(dev, true); err != nil {
			t.Fatal(err)
		}
	}
	return link.CanvasSync{ID: m.liveRoom().ID}
}

func pullLive(t *testing.T, c link.Client, q link.CanvasSync) link.LiveCanvas {
	t.Helper()
	v, err := c.SyncCanvas(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLiveCanvasConcurrentEditors(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	tablet := trustedPair(t, m, true)
	private := trustedPair(t, m, true)
	reader := grantWork(t, m, false)
	var g workflow.Canvas
	g.Starter(2, "camera")
	g.Image = "sdxl.safetensors"
	q := liveFixture(t, m, g, 2)
	if v := fetchWork(t, private).Work.Studio; v.Live != nil {
		t.Fatal("invitation leaked")
	}
	for _, c := range []link.Client{private, reader} {
		if _, err := c.SyncCanvas(t.Context(), q); !errors.Is(err, link.ErrAccess) {
			t.Fatal("grant bypass", err)
		}
	}
	v := fetchWork(t, phone).Work.Studio
	if v.Live == nil || v.Live.Slot != nil || len(v.Live.Members) != 2 || v.Canvas.Version != "" {
		t.Fatal("invalid roster or private draft")
	}
	first := pullLive(t, phone, q)
	q.Version = first.Version
	if !workflow.EqualContent(g, first.Slot.Graph) || first.Slot.Graph.Selected != 0 || pullLive(t, tablet, q).Slot != nil {
		t.Fatal("poll sent unnecessary payload")
	}
	// Deliberately race writes based on one common revision.
	editors := [2]link.Client{phone, tablet}
	results := [2]link.LiveCanvas{}
	changes := [2]workflow.Canvas{g.Clone(), g.Clone()}
	changes[0].Nodes[0].Text = "sunrise"
	changes[1].Nodes[1].X = 90
	var wg sync.WaitGroup
	for i, c := range editors {
		wg.Go(func() {
			req := q
			req.Graph = &changes[i]
			var err error
			results[i], err = c.SyncCanvas(t.Context(), req)
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if results[0].Applied == results[1].Applied || results[0].Version != results[1].Version {
		t.Fatal("CAS failed", results)
	}
	loser := 0
	if results[0].Applied {
		loser = 1
	}
	// A desktop edit races the retry, while the phone goes offline.
	m.mu.Lock()
	r := m.liveRoom()
	local := r.Graph.Clone()
	local.Nodes[0].Sampling.Seed = 391
	err := m.writeLive(r.ID, r.Version, local, nil)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	remote := pullLive(t, editors[loser], q)
	candidate, conflicts := workflow.MergeCanvas(g, changes[loser], remote.Slot.Graph)
	if len(conflicts) != 0 {
		t.Fatal("independent changes conflict", conflicts)
	}
	stale := pullLive(t, editors[loser], link.CanvasSync{ID: q.ID, Version: results[loser].Version, Graph: &candidate})
	if stale.Applied || stale.Version != remote.Version {
		t.Fatal("lost concurrent edit")
	}
	update := link.CanvasSync{ID: q.ID, Version: remote.Version, Graph: &candidate}
	saved := pullLive(t, editors[loser], update)
	if !saved.Applied || saved.Version == remote.Version {
		t.Fatal("not saved")
	}
	if again := pullLive(t, editors[loser], update); again.Applied || again.Version != saved.Version {
		t.Fatal("lost response replay")
	}
	next := reopenPool(t, m)
	recovered := pullLive(t, phone, q)
	doc := recovered.Slot.Graph
	if recovered.Version != saved.Version || doc.Nodes[0].Text != "sunrise" || doc.Nodes[0].Sampling.Seed != 391 || doc.Nodes[1].X != 90 {
		t.Fatal("three-way edits lost on restart", doc)
	}
	if other := fetchWork(t, tablet).Work.Studio; other.Canvas.Version != "" || other.Incoming != nil {
		t.Fatal("live replaced personal draft")
	}
	next.mu.Lock()
	dev := next.sharing.host.Devices()[0]
	err = next.setLiveMember(dev, false)
	next.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = phone.SyncCanvas(t.Context(), q); !errors.Is(err, link.ErrAccess) {
		t.Fatal("removed member", err)
	}
	next.mu.Lock()
	err = next.endLive()
	next.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tablet.SyncCanvas(t.Context(), update); !errors.Is(err, link.ErrAccess) {
		t.Fatal("closed room", err)
	}
}

func TestLiveCanvasExecution(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	tablet := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	g.Nodes[0].Text = "a shared brief"
	q := liveFixture(t, m, g, 2)
	first := pullLive(t, tablet, q)
	q.Version = first.Version
	op := link.Operation{Mode: "canvas-live-run", Peer: q.ID, Target: q.Version}
	cmd := studioCommand(t, tablet, op)
	if err := tablet.Send(t.Context(), link.Command{Op: cmd.Op}); err == nil {
		t.Fatal("ran without a ticket")
	}
	g.Nodes[0].Text = "a new brief"
	next := pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: first.Version, Graph: &g})
	if err := tablet.Send(t.Context(), cmd); err == nil {
		t.Fatal("obsolete preview ran")
	}
	op.Target = next.Version
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err != nil {
		t.Fatal(err)
	}
	finishedPlan(t, m)
	q.Version = next.Version
	if unchanged := pullLive(t, tablet, q); unchanged.Slot != nil || !unchanged.Submitted {
		t.Fatal("lightweight poll missed run")
	}
	same := pullLive(t, phone, link.CanvasSync{ID: q.ID, Version: q.Version, Graph: &g})
	if !same.Submitted || same.Version != q.Version {
		t.Fatal("no-op must preserve confirmation guard")
	}
	if err := tablet.Send(t.Context(), studioCommand(t, tablet, op)); err == nil {
		t.Fatal("double execution")
	}
	if len(fetchWork(t, phone).Work.Studio.Items) != 1 || len(fetchWork(t, tablet).Work.Studio.Items) != 0 {
		t.Fatal("result recipient changed")
	}
}

func TestLiveCanvasReferenceScope(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	tablet := trustedPair(t, m, true)
	other := trustedPair(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	var b bytes.Buffer
	if err = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	ref, err := workflow.ImportReference(dir, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	data, err := ref.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var g workflow.Canvas
	g.Add("shot")
	g.Image = "sdxl.safetensors"
	q := liveFixture(t, m, g, 2)
	m.mu.Lock()
	s := m.studioFor(m.sharing.host.Devices()[0])
	err = s.add(ref.Name, describeStudio(data), "")
	id := s.items[0].Output.ID
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	g.Nodes[0].Frame = id
	q.Version = pullLive(t, phone, q).Version
	edit := link.CanvasSync{ID: q.ID, Version: q.Version, Graph: &g}
	if _, err = tablet.SyncCanvas(t.Context(), edit); !errors.Is(err, link.ErrConflict) {
		t.Fatal("inbox access bypass", err)
	}
	if v := pullLive(t, phone, edit); !v.Applied {
		t.Fatal("authorized reference rejected")
	}
	latest := pullLive(t, tablet, q)
	payload, _ := json.Marshal(latest)
	if len(latest.Items) != 1 || latest.Items[0].ID != latest.Slot.Graph.Nodes[0].Frame || bytes.Contains(payload, []byte(id)) || bytes.Contains(payload, []byte(ref.Name)) {
		t.Fatal("grant not isolated")
	}
	var got bytes.Buffer
	if err = other.FetchOutput(t.Context(), latest.Items[0], &got, nil); err == nil {
		t.Fatal("nonmember read image")
	}
	if err = tablet.FetchOutput(t.Context(), latest.Items[0], &got, nil); err != nil || !bytes.Equal(data, got.Bytes()) {
		t.Fatal("photo corrupted", err)
	}
	m.mu.Lock()
	current := m.liveDesktopGraph(g, map[int]workflow.Reference{0: ref})
	if !workflow.EqualContent(current, m.liveRoom().Graph) {
		t.Error("desktop identity changed")
	}
	g.Nodes[0].Frame = ""
	err = m.writeLive(q.ID, latest.Version, g, nil)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err = tablet.FetchOutput(t.Context(), latest.Items[0], &got, nil); err == nil {
		t.Fatal("stale access to removed image")
	}
	if len(fetchWork(t, tablet).Work.Studio.Items) != 0 {
		t.Fatal("live media leaked into personal inbox")
	}
}

func TestLiveCanvasRejectsInvalid(t *testing.T) {
	m := workspaceModel(t)
	c := grantWork(t, m, true)
	var g workflow.Canvas
	g.Add("md")
	q := liveFixture(t, m, g, 1)
	version := pullLive(t, c, q).Version
	t.Setenv("WOODY_TEST_API_KEY", "private-test-value-123456")
	g.Nodes[0].Text = "private-test-value-123456"
	if _, err := c.SyncCanvas(t.Context(), link.CanvasSync{ID: q.ID, Version: version, Graph: &g}); !errors.Is(err, link.ErrConflict) {
		t.Fatal("secret published", err)
	}
	g.Nodes[0].Text = "draft"
	g.Nodes[0].Inputs = []int{g.Nodes[0].ID}
	if _, err := c.SyncCanvas(t.Context(), link.CanvasSync{ID: q.ID, Version: version, Graph: &g}); !errors.Is(err, link.ErrConflict) {
		t.Fatal("invalid link", err)
	}
	if pullLive(t, c, q).Version != version {
		t.Fatal("bad write consumed revision")
	}
}

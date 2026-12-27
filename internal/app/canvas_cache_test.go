package app

import (
	"slices"
	"testing"

	"woody/internal/link"
	"woody/internal/workflow"
)

func TestCanvasCacheAcrossEditorsAndRestart(t *testing.T) {
	m := workspaceModel(t)
	phone, tablet := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	unrelated := g.Add("md")
	target := g.Add("md")
	g.Node(target).Text = "shared"
	q := liveFixture(t, m, g, 2)
	v := pullLive(t, phone, q)
	if err := phone.Send(t.Context(), studioCommand(t, phone, partialOp(v, target))); err != nil {
		t.Fatal(err)
	}
	first := finishedPlan(t, m)
	if first.CacheHits() != 0 || !slices.Equal(pullLive(t, tablet, q).Cached, []int{target}) {
		t.Fatal("unfinished sibling obscured branch estimate")
	}
	original := fetchWork(t, phone).Work.Studio.Items[0]
	current := boardEdit(t, tablet, v, "finished")
	if !slices.Equal(current.Cached, []int{target}) {
		t.Fatal("a sibling edit invalidated the target")
	}
	next := reopenPool(t, m)
	// A phone's output is reusable in the desktop's current authorized board.
	func() {
		next.mu.Lock()
		defer next.mu.Unlock()
		next.openCreative("")
		if err := next.enterDesktopLive(false); err != nil {
			t.Fatal(err)
		}
		directorApproval(t, next)
		if !slices.Equal(next.cacheEstimate(next.director.approved), []bool{false, true}) {
			t.Fatal("missing desktop forecast")
		}
		next.admitRoutine()
	}()
	full := finishedPlan(t, next)
	if full.CacheHits() != 1 || full.Steps[1].Output != first.Steps[0].Output {
		t.Fatal("lost mobile cache on restart")
	}
	if err := tablet.Send(t.Context(), studioCommand(t, tablet, partialOp(current, unrelated))); err != nil {
		t.Fatal(err)
	}
	branch := finishedPlan(t, next)
	if branch.CacheHits() != 1 || branch.Steps[0].Output != full.Steps[0].Output {
		t.Fatal("tablet did not reuse desktop output")
	}
	a, b := fetchWork(t, phone).Work.Studio, fetchWork(t, tablet).Work.Studio
	if len(a.RecentRuns) != 1 || a.RecentRuns[0].CacheHits != 0 || len(b.RecentRuns) != 1 || b.RecentRuns[0].CacheHits != 1 || len(b.Items) != 1 || b.Items[0].Digest == original.Digest {
		t.Fatal("delivery or cache hit count crossed recipients")
	}
	if err := phone.Send(t.Context(), studioCommand(t, phone, partialOp(current, target))); err != nil {
		t.Fatal(err)
	}
	if finishedPlan(t, next).CacheHits() != 1 || fetchWork(t, phone).Work.Studio.Items[0].ID != original.ID {
		t.Fatal("reuse broke the original inbox reference")
	}
	if err := boardAction(t, phone, current, "restore", v.Version); err != nil {
		t.Fatal(err)
	}
	if restored := pullLive(t, phone, q); !slices.Equal(restored.Cached, []int{target}) || restored.Submitted || len(restored.Runs) != 0 {
		t.Fatal("rollback restored approval or lost a matching result")
	}
}

func TestCanvasCacheGrantBoundaries(t *testing.T) {
	m := workspaceModel(t)
	phone, guest := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("md")
	g.Node(id).Text = "private first version"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	if err := boardAction(t, phone, v, "run", ""); err != nil {
		t.Fatal(err)
	}
	finishedPlan(t, m)
	if len(pullLive(t, phone, q).Cached) != 1 {
		t.Fatal("missing own forecast")
	}
	if err := sendGraph(t, phone, "", g); err != nil {
		t.Fatal(err)
	}
	private := fetchWork(t, phone).Work.Studio
	if len(private.Cached) > 0 {
		t.Fatal("shared cache available in a private draft")
	}
	op := link.Operation{Mode: "canvas-run", Target: private.Canvas.Version}
	if err := phone.Send(t.Context(), studioCommand(t, phone, op)); err != nil {
		t.Fatal(err)
	}
	if finishedPlan(t, m).CacheHits() != 0 || !slices.Equal(fetchWork(t, phone).Work.Studio.Cached, []int{id}) {
		t.Fatal("wrong private cache domain")
	}
	if err := sendGraph(t, guest, "", g); err != nil || len(fetchWork(t, guest).Work.Studio.Cached) > 0 {
		t.Fatal("another grant could probe the private cache", err)
	}
	boardEdit(t, phone, v, "ready to share")
	m.mu.Lock()
	err := m.setLiveMember(m.sharing.host.Devices()[1], true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	guestView := pullLive(t, guest, q)
	probe := boardEdit(t, guest, guestView, g.Nodes[0].Text)
	if len(probe.Cached) > 0 {
		t.Fatal("new member could probe pre-invitation history")
	}
	second := liveFixture(t, m, g, 2)
	if len(pullLive(t, phone, second).Cached) > 0 {
		t.Fatal("same node identity crossed boards")
	}
}

func TestCanvasCacheExportSeeds(t *testing.T) {
	m := workspaceModel(t)
	phone, tablet := trustedPair(t, m, true), trustedPair(t, m, true)
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	shot := g.Add("shot")
	g.Node(shot).Text = "morning"
	other := g.Add("shot")
	g.Node(other).Text = "sunset"
	g.Node(other).Sampling.Seed = 1234
	q := liveFixture(t, m, g, 2)
	a, b := pullLive(t, phone, q), pullLive(t, tablet, q)
	if len(a.AutoSeeds) != 1 || a.AutoSeeds[shot] <= 0 || a.AutoSeeds[shot] != b.AutoSeeds[shot] || a.Slot.Graph.Node(shot).Sampling.Seed != 0 {
		t.Fatal("automatic seed must be shared without changing the draft", a.AutoSeeds, b.AutoSeeds)
	}
}

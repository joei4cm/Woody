package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

func TestNodeLibraryForkAfterHistoryRemoval(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	a, b := g.Add("md"), g.Add("md")
	g.Node(a).Text = "opening shot"
	g.Node(b).Text = "last scene"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	if err := boardAction(t, phone, v, "run", ""); err != nil {
		t.Fatal(err)
	}
	first := finishedPlan(t, m)
	m.mu.Lock()
	m.changeRoutine(first.ID, "remove")
	remaining := len(m.director.Tasks)
	m.mu.Unlock()
	if remaining != 0 {
		t.Fatal("history was not removed")
	}
	next := reopenPool(t, m)
	origin := pullLive(t, phone, q)
	entry := origin.NodeCache[a]
	if !entry.Hit || entry.Shared || entry.Bytes != int64(len("opening shot")) || len(entry.Results) != 1 {
		t.Fatalf("lost after restart %#v", entry)
	}
	fork := makeFork(t, phone, origin)
	if n := fork.NodeCache[a]; !n.Shared || !n.Hit || len(n.Results) != 1 || entry.Results[0].ID == n.Results[0].ID {
		t.Fatal("fork should be warm, with distinct handles", n)
	}
	var data bytes.Buffer
	if err := phone.FetchOutput(t.Context(), fork.NodeCache[a].Results[0], &data, nil); err != nil || data.String() != "opening shot" {
		t.Fatal("failed to fetch shared artifact", err)
	}
	edited := boardEdit(t, phone, fork, "new shot")
	if x := edited.NodeCache[a]; x.Hit || x.Bytes != 0 || len(x.Results) > 0 || !edited.NodeCache[b].Shared {
		t.Fatal("foreign history visible or sibling missed", edited.NodeCache)
	}
	if phone.FetchOutput(t.Context(), fork.NodeCache[a].Results[0], io.Discard, nil) == nil {
		t.Fatal("old revision handle still valid")
	}
	if err := boardAction(t, phone, edited, "run", ""); err != nil {
		t.Fatal(err)
	}
	second := finishedPlan(t, next)
	if second.CacheHits() != 1 || second.Steps[1].Output != first.Steps[1].Output || second.Steps[0].Output == first.Steps[0].Output {
		t.Fatal("sibling was recomputed")
	}
	third := boardEdit(t, phone, edited, "newer shot")
	if x := third.NodeCache[a]; x.Reason != "提示词已变化" || len(x.Results) != 1 || x.Bytes != int64(len("new shot")) {
		t.Fatal("missing local history", x)
	}
	if err := boardAction(t, phone, third, "run", ""); err != nil {
		t.Fatal(err)
	}
	finishedPlan(t, next)
	newest := pullLive(t, phone, link.CanvasSync{ID: fork.ID})
	if x := newest.NodeCache[a]; !x.Hit || len(x.Results) != 2 || x.LastReason != "提示词已变化" || x.Bytes != int64(len("new shot")+len("newer shot")) {
		t.Fatal("wrong history", x)
	}
	merged := compareFork(t, phone, newest)
	if err := phone.Send(t.Context(), studioCommand(t, phone, merged.Operation(nil))); err != nil {
		t.Fatal(err)
	}
	root := pullLive(t, phone, q)
	if x := root.NodeCache[a]; !x.Shared || !x.Hit || len(x.Results) != 2 {
		t.Fatal("merge did not reuse fork or exposed other history", x)
	}
	raw, _ := json.Marshal(root.NodeCache)
	if bytes.Contains(raw, []byte(second.Steps[1].Output)) || bytes.Contains(raw, []byte(second.CacheOwner)) || bytes.Contains(raw, []byte(second.CacheScope)) {
		t.Fatal("exposed host identity")
	}
}

func TestNodeLibraryGrantAndRemoval(t *testing.T) {
	m := workspaceModel(t)
	phone, tablet := trustedPair(t, m, true), trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("md")
	g.Node(id).Text = "private"
	q := liveFixture(t, m, g, 1)
	origin := pullLive(t, phone, q)
	if err := boardAction(t, phone, origin, "run", ""); err != nil {
		t.Fatal(err)
	}
	done := finishedPlan(t, m)
	fork := makeFork(t, phone, pullLive(t, phone, q))
	shared := fork.NodeCache[id]
	if !shared.Shared || len(shared.Results) != 1 {
		t.Fatal(shared)
	}
	old := shared.Results[0]
	if tablet.FetchOutput(t.Context(), old, io.Discard, nil) == nil {
		t.Fatal("cross-grant read")
	}
	m.mu.Lock()
	err := m.selectLive(fork.ID)
	if err == nil {
		err = m.setLiveMember(m.sharing.host.Devices()[1], true)
	}
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if phone.FetchOutput(t.Context(), old, io.Discard, nil) == nil {
		t.Fatal("stale source membership")
	}
	for _, c := range []link.Client{phone, tablet} {
		x := pullLive(t, c, link.CanvasSync{ID: fork.ID}).NodeCache[id]
		if x.Hit || len(x.Results) > 0 || x.Bytes != 0 {
			t.Fatal("source visible to wider audience")
		}
	}
	m.mu.Lock()
	m.creative.deleting = done.Steps[0].Output
	m.removeOutput(done.Steps[0].Output)
	m.mu.Unlock()
	if n := pullLive(t, phone, q).NodeCache[id]; n.Hit || n.Reason != "产物已移除" || n.Bytes != 0 || len(n.Results) > 0 {
		t.Fatal("deleted output still visible", n)
	}
}

func TestNodeLibrarySeedLineage(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	g := workflow.Canvas{Image: "sdxl.safetensors"}
	a := g.Add("shot")
	g.Node(a).Text = "sunlight"
	q := liveFixture(t, m, g, 1)
	v := pullLive(t, phone, q)
	f := makeFork(t, phone, v)
	if v.AutoSeeds[a] == 0 || f.AutoSeeds[a] != v.AutoSeeds[a] {
		t.Fatal("fork changed automatic seed")
	}
	other := liveFixture(t, m, g, 1)
	if pullLive(t, phone, other).AutoSeeds[a] == v.AutoSeeds[a] {
		t.Fatal("unrelated canvas shared seed")
	}
}

type libraryMovie []byte

func (libraryMovie) Submit(context.Context, string, string, []byte) (workflow.Job, error) {
	return workflow.Job{ID: "test", Video: true}, nil
}
func (libraryMovie) SubmitSample(context.Context, string, string, []byte, workflow.Sampling, string) (workflow.Job, error) {
	return workflow.Job{ID: "test", Video: true}, nil
}
func (clip libraryMovie) Result(context.Context, workflow.Job) ([]byte, error) {
	return []byte(clip), nil
}

func TestNodeLibraryVideoPreview(t *testing.T) {
	enc, err := exec.Command("ffmpeg", "-encoders").Output()
	if _, probe := exec.LookPath("ffprobe"); probe != nil || err != nil || !bytes.Contains(enc, []byte("libx264")) {
		t.Skip("FFmpeg, FFprobe and libx264 required")
	}
	name := filepath.Join(t.TempDir(), "fixture.mp4")
	if data, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x90:rate=6", "-frames:v", "14", "-c:v", "libx264", "-pix_fmt", "yuv420p", name).CombinedOutput(); err != nil {
		t.Fatal(string(data), err)
	}
	media, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("video")
	g.SetModel(id, "wan2.1_t2v_1.3B_fp16.safetensors")
	g.Node(id).Text = "a moving landscape"
	q := liveFixture(t, m, g, 1)
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.loadNodeCache()
	bindDeviceCache(&r, g, m.canvasScope(q.ID, ""))
	r.CacheOwner = m.boardOwner(q.ID)
	dir, err := m.outputRoot(true)
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	r.State, r.Created = workflow.Running, time.Now()
	if err := workflow.Run(t.Context(), dir, &r, libraryMovie(media), func(workflow.Routine) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r.State = workflow.Finished
	m.mu.Lock()
	saved := m.director.cache.Record(dir, r)
	m.bumpCache()
	m.mu.Unlock()
	if !saved {
		t.Fatal("missing history")
	}
	v := pullLive(t, c, q)
	history := v.NodeCache[id]
	if history.Hit || len(history.Results) != 1 || history.Reason != "无法核验模型版本" {
		t.Fatal("unknown model reused or no preview", history)
	}
	out := history.Results[0]
	preview, err := c.FetchNodePreview(t.Context(), out)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(preview))
	if err != nil || cfg.Width < 1080 || cfg.Height < 432 {
		t.Fatal(err, cfg)
	}
	// A new revision between decoding and publication invalidates the handle.
	m.mu.Lock()
	prepare := m.sharing.host.PreviewNode
	m.sharing.host.PreviewNode = func(d *link.Device, req link.OutputRead) (link.NodePreview, error) {
		p, err := prepare(d, req)
		render := p.Render
		p.Render = func(ctx context.Context) ([]byte, error) {
			b, e := render(ctx)
			m.mu.Lock()
			updated := g.Clone()
			updated.Node(id).Text = "replacement"
			e2 := m.publishLive(*m.liveRoom(), updated, nil, nil, "Woody")
			m.mu.Unlock()
			if e2 != nil {
				t.Error(e2)
			}
			return b, e
		}
		return p, err
	}
	m.mu.Unlock()
	if data, err := c.FetchNodePreview(t.Context(), out); err == nil || len(data) != 0 {
		t.Fatal("stale preview released")
	}
}

func TestNodeLibrarySubstitution(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("md")
	g.Node(id).Text = "first"
	q := liveFixture(t, m, g, 1)
	if err := boardAction(t, c, pullLive(t, c, q), "run", ""); err != nil {
		t.Fatal(err)
	}
	done := finishedPlan(t, m)
	result := pullLive(t, c, q).NodeCache[id].Results[0]
	dir, err := m.outputRoot(false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err = dir.WriteFile(done.Steps[0].Output, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err = c.FetchOutput(t.Context(), result, &got, nil); err == nil || got.Len() != 0 {
		t.Fatal("served modified block")
	}
	if entry := pullLive(t, c, q).NodeCache[id]; entry.Reason != "产物校验失败" || entry.Hit || entry.Bytes != 0 {
		t.Fatal(entry)
	}
}

func TestNodeLibraryUpgrade(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	var g workflow.Canvas
	id := g.Add("md")
	g.Node(id).Text = "retained"
	if err := sendGraph(t, c, "", g); err != nil {
		t.Fatal(err)
	}
	v := fetchWork(t, c).Work.Studio
	if err := c.Send(t.Context(), studioCommand(t, c, link.Operation{Mode: "canvas-run", Target: v.Canvas.Version})); err != nil {
		t.Fatal(err)
	}
	finishedPlan(t, m)
	// Simulate the previous release's private device cache and journal.
	m.mu.Lock()
	d := &m.director
	r := &d.Tasks[0]
	r.CacheOwner = ""
	r.Steps[0].CacheResult = workflow.CacheResult{}
	d.cache = workflow.CacheIndex{}
	m.saveNodeCache()
	ok := m.saveDirector()
	m.mu.Unlock()
	if !ok {
		t.Fatal("cannot save old journal")
	}
	next := reopenPool(t, m)
	next.mu.Lock()
	next.loadDirector()
	next.mu.Unlock()
	waitFor(t, func() bool { next.mu.Lock(); defer next.mu.Unlock(); return !next.director.indexing })
	if !fetchWork(t, c).Work.Studio.NodeCache[id].Hit {
		t.Fatal("pre-index output not available to original grant")
	}
	next.mu.Lock()
	defer next.mu.Unlock()
	migrated := next.director.Tasks[0]
	if migrated.CacheOwner != migrated.CacheScope || !next.canvasCache(migrated).Estimate(migrated)[0] {
		t.Fatal("missing converted record")
	}
	next.changeRoutine(migrated.ID, "remove")
	if !next.canvasCache(migrated).Estimate(migrated)[0] {
		t.Fatal("migration still relied on journal")
	}
}

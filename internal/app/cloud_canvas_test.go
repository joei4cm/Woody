package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestCloudCanvasInspector(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only-key")
	d.addNode("shot", "")
	d.proposal.Steps[0].Text = "暮色中的海岸，暖光穿过薄雾。"
	m.setCanvasModel(workflow.Soul)
	d.addNode("video", "")
	d.setClipModel(0, workflow.SeedanceFrame)
	d.Clips[0].Prompt = "沿礁石缓慢推进，保持地平线稳定。"
	d.Clips[0].Source = 0
	d.selectNode(firstClip)
	tt := ui.NewTester(m.View, 1280, 800)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	snap := func(name string) { tt.Frame(); tt.Frame(); testui.Capture(t, tt, "cloud-desktop-"+name) }
	snap("node")
	if !slices.Contains(tt.Texts(), "首帧将上传到 Higgsfield") || slices.Contains(tt.Texts(), "采样参数") {
		t.Fatal(tt.Texts())
	}
	m.cloud.open = true
	snap("providers")
	tt.SetSize(840, 620)
	snap("compact")
	m.cloud.open = false
	r, err := m.compileRoutine(time.Now())
	if err != nil || r.CloudApproved {
		t.Fatal(err)
	}
	d.approved, d.reviewing = r, true
	tt.SetSize(1152, 800)
	snap("review")
	if !slices.Contains(tt.Texts(), "最多 2 次云端生成") {
		t.Fatal(tt.Texts())
	}
	m.cloud.client = workflow.Cloud{}
	m.admitRoutine()
	if len(d.Tasks) != 0 {
		t.Fatal("admitted after disconnect")
	}
}

func TestCloudCanvasMobileApproval(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	m.mu.Lock()
	m.cloud.client = m.cloud.client.WithHiggsfield("host-only-secret")
	m.mu.Unlock()
	var g workflow.Canvas
	g.Add("shot")
	g.Nodes[0].Text = "sunrise"
	g.Image = workflow.Soul
	if err := sendGraph(t, c, "", g); err != nil {
		t.Fatal(err)
	}
	v := fetchWork(t, c).Work.Studio
	b, _ := json.Marshal(v)
	if !slices.Contains(v.Models, g.Image) || strings.Contains(string(b), "host-only") {
		t.Fatal("invalid cloud projection")
	}
	op := link.Operation{Mode: "canvas-run", Target: v.Canvas.Version}
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err == nil {
		t.Fatal("old client could spend credits")
	}
	m.mu.Lock()
	m.cloud.client = workflow.Cloud{}
	m.mu.Unlock()
	op.CloudApproved = true
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err == nil {
		t.Fatal("revoked provider")
	}
}

func TestCloudCanvasDisableStopsActiveAndQueued(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.loadDirector()
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only-key")
	d := &m.director
	d.addNode("shot", "")
	d.proposal.Steps[0].Text = "water"
	m.setCanvasModel(workflow.Soul)
	r, err := m.compileRoutine(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r.ID = strings.Repeat("a", 26)
	r.CloudApproved = true
	d.Tasks = []workflow.Routine{r, r}
	d.Tasks[1].ID = strings.Repeat("b", 26)
	d.active = r.ID
	d.Tasks[0].State = workflow.Running
	stopped := false
	d.cancel = func() { stopped = true }
	m.disableCloud(true)
	if !stopped || d.Tasks[1].State != workflow.Paused || m.cloud.client.Ready(r) {
		t.Fatal("worker still authorized")
	}
}

func TestCloudCappedDeviceRun(t *testing.T) {
	m := workspaceModel(t)
	c := trustedPair(t, m, true)
	other := trustedPair(t, m, true)
	m.mu.Lock()
	m.cloud.client = m.cloud.client.WithHiggsfield("test-only")
	m.mu.Unlock()
	var g workflow.Canvas
	id := g.Add("shot")
	g.Image = workflow.Soul
	g.Node(id).Text = "lighthouse"
	if err := sendGraph(t, c, "", g); err != nil {
		t.Fatal(err)
	}
	v := fetchWork(t, c).Work.Studio
	if !v.BudgetSupport || !v.MotionPreview {
		t.Fatal("missing capabilities")
	}
	op := link.Operation{Mode: "canvas-capped-run", CloudApproved: true, Target: v.Canvas.Version, CloudLimit: 2}
	if c.Send(t.Context(), studioCommand(t, c, op)) == nil {
		t.Fatal("accepted invalid limit")
	}
	op.CloudLimit = 0
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.director.Tasks) > 0 && m.director.Tasks[0].Budget.Blocked
	})
	v = fetchWork(t, c).Work.Studio
	if len(v.Plans) != 1 || v.Plans[0].State != workflow.Paused || !v.Plans[0].Budget.Blocked || v.Plans[0].Budget.Used != 0 {
		t.Fatal(v.Plans)
	}
	// Keep the scheduler occupied to exercise approval without using a real service.
	m.mu.Lock()
	m.director.active = "hold"
	m.mu.Unlock()
	renew := link.Operation{Mode: "renew-cloud", Target: v.Plans[0].ID, CloudLimit: 1, CloudApproved: true}
	if other.Send(t.Context(), studioCommand(t, other, renew)) == nil {
		t.Fatal("other grant changed the budget")
	}
	if err := c.Send(t.Context(), studioCommand(t, c, renew)); err != nil {
		t.Fatal(err)
	}
	if c.Send(t.Context(), studioCommand(t, c, renew)) == nil {
		t.Fatal("duplicate approval")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.director.Tasks[0]
	if r.Budget.Blocked || r.Budget.Limit != 1 || r.State != workflow.Waiting {
		t.Fatal(r.State, r.Budget)
	}
	m.director.Tasks = nil
	m.director.active = ""
}

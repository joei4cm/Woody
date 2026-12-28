package app

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestRepairGrantAndRetry(t *testing.T) {
	requests := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests <- string(b)
		io.WriteString(w, `{"content":[{"text":"{\"cause\":\"Model unavailable.\",\"check\":\"Inspect the checkpoint list.\"}"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "test-only")
	m := workspaceModel(t)
	t.Cleanup(m.CloseSharing)
	m.own = []provider.ConfiguredAgent{{ID: "writer", ModelID: "abc"}}
	m.SelectAgent("provider:writer")
	c := trustedPair(t, m, true)
	m.mu.Lock()
	dev := m.sharing.host.Devices()[0]
	m.mu.Unlock()
	other := trustedPair(t, m, true)
	r := workflow.Routine{ID: rand.Text(), Created: time.Now(), Due: time.Now(), Label: "phone", Wired: true, Project: m.repoPath, Trigger: "device", Recipient: planRecipient(dev), State: workflow.Uncertain, Image: "private-model.safetensors", Steps: []workflow.Step{{Idea: workflow.Idea{Tool: "shot", Text: "private-prompt"}}}}
	r.Diagnose(workflow.ErrJob)
	m.mu.Lock()
	m.loadDirector()
	m.director.active = "hold"
	m.director.Tasks = []workflow.Routine{r}
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.director.active = ""; m.director.Tasks = nil; m.mu.Unlock() }()
	v := fetchWork(t, c).Work.Studio
	op := link.Operation{Mode: "repair-review", Target: r.ID, OriginVersion: r.Incident.ID, Node: v.Planner, Meta: "en"}
	if len(v.Plans) != 1 || v.Plans[0].Repair.Incident != r.Incident || len(fetchWork(t, other).Work.Studio.Plans) != 0 {
		t.Fatal("scope")
	}
	if other.Send(t.Context(), studioCommand(t, other, op)) == nil {
		t.Fatal("foreign device")
	}
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { v = fetchWork(t, c).Work.Studio; return !v.Plans[0].Repair.Checking })
	if !strings.Contains(v.Plans[0].Repair.Advice, "checkpoint") {
		t.Fatal(v.Plans)
	}
	raw := <-requests
	for _, private := range []string{"private-", r.ID, r.Recipient, r.Incident.ID} {
		if strings.Contains(raw, private) {
			t.Fatal("private info in request")
		}
	}
	op = link.Operation{Mode: "repair-retry", Target: r.ID, OriginVersion: r.Incident.ID}
	if c.Send(t.Context(), studioCommand(t, c, op)) == nil {
		t.Fatal("silent resubmission")
	}
	op.AcceptRisk = true
	if other.Send(t.Context(), studioCommand(t, other, op)) == nil {
		t.Fatal("foreign recovery")
	}
	if err := c.Send(t.Context(), studioCommand(t, c, op)); err != nil {
		t.Fatal(err)
	}
	if c.Send(t.Context(), studioCommand(t, c, op)) == nil || fetchWork(t, c).Work.Studio.Plans[0].Repair.Incident.ID != "" {
		t.Fatal("stale incident")
	}
}

func TestRepairDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	d.member = "fake"
	r := workflow.Routine{ID: rand.Text(), Trigger: "now", State: workflow.Uncertain, Created: time.Now(), Wired: true, Image: "coast.safetensors", Steps: []workflow.Step{{Idea: workflow.Idea{Tool: "shot", Text: "山谷日落 · 开场分镜"}, Output: "art.png"}, {Idea: workflow.Idea{Tool: "video", Text: "沿河谷推进"}, Model: workflow.SeedanceFrame, Inputs: []int{0}, Pending: &workflow.Job{ID: "secret", Video: true}}, {Idea: workflow.Idea{Tool: "video"}, Model: "svd_xt.safetensors", Inputs: []int{0}}}}
	r.Incident = workflow.Incident{ID: rand.Text(), Findings: [2]workflow.Finding{{Code: workflow.FaultQuota, Provider: "Higgsfield", Node: 2, Receipt: true}, {Code: workflow.FaultMemory, Provider: "ComfyUI", Node: 3}}}
	d.focus, d.Tasks = r.ID, []workflow.Routine{r}
	tt := ui.NewTester(m.View, 1150, 820)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "显存不足") {
		t.Fatal(tt.Texts())
	}
	tt.Scroll(160, 789, 0, 680)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	testui.Capture(t, tt, "repair-desktop")
}

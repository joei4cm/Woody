package app

import (
	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/testui"
	"woody/internal/workflow"
)

func TestTrialAdmission(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	var g workflow.Canvas
	g.Starter(2, "sunrise")
	g.Image = "sdxl.safetensors"
	g.Nodes[1].Text = "dawn"
	for _, j := range []int{2, 3} {
		g.SetModel(g.Nodes[j].ID, "svd_xt.safetensors")
	}
	m.mu.Lock()
	m.loadDirector()
	m.director.GPUHold = true
	m.studioFor(m.sharing.host.Devices()[0]).models = []string{g.Image, g.Nodes[2].Model}
	m.mu.Unlock()
	if err := sendGraph(t, phone, "", g); err != nil {
		t.Fatal(err)
	}
	v := fetchWork(t, phone).Work.Studio
	if !v.TrialSupport {
		t.Fatal("unsupported")
	}
	op := link.Operation{Mode: "canvas-trial-run", Target: v.Canvas.Version, Audition: workflow.TrialChoice{Node: 3}}
	send := func(o link.Operation) error { return phone.Send(t.Context(), studioCommand(t, phone, o)) }
	bad := op
	bad.Mode = "canvas-run"
	if send(bad) == nil {
		t.Fatal("missing trial intent")
	}
	bad = op
	bad.Audition.Node = 4
	if send(bad) == nil {
		t.Fatal("wrong node")
	}
	bad = op
	bad.Audition.Judge = "unselected"
	if send(bad) == nil {
		t.Fatal("wrong reviewer")
	}
	if err := send(op); err != nil {
		t.Fatal(err)
	}
	if send(op) == nil {
		t.Fatal("replay")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.director.Tasks) != 1 || m.director.Tasks[0].Trial.B != 5 {
		t.Fatal("unexpected tasks")
	}
}

func TestQualityDesktop(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openCreative("")
	m.creative.mode = directorMode
	d := &m.director
	var g workflow.Canvas
	g.Starter(2, "北岸 · 暮色中的灯塔")
	g.Image = "coast.safetensors"
	g.Nodes[1].Text = "推近，海面映出第一道光"
	for _, j := range []int{2, 3} {
		g.SetModel(g.Nodes[j].ID, "svd_xt.safetensors")
	}
	r, _, err := g.Compile()
	if err != nil || r.StartTrial(3, true) != nil {
		t.Fatal(err)
	}
	r.ID, r.Trigger, r.State, r.Created = rand.Text(), "now", workflow.Finished, time.Now()
	r.Trial.Pick, r.Trial.Used = 5, true
	r.Steps[5].Inputs[0] = 4
	for i := range r.Steps {
		r.Steps[i].Output = "clip.mp4"
		if i < 2 {
			r.Steps[i].Output = "frame.png"
		}
	}
	r.Trial.Grades = [2]workflow.Quality{{Checked: true, Samples: 24, Black: 42, Still: 82}, {Checked: true, Samples: 24, Black: 4, Still: 8}}
	r.Quality = workflow.Quality{Checked: true, Assembled: true, Width: 1920, Height: 1080, Millis: 8200, Samples: 24, Black: 4, Still: 12, Audio: true, DriftMS: 17}
	d.focus, d.Tasks = r.ID, []workflow.Routine{r}
	tt := ui.NewTester(m.View, 1100, 880)
	tt.SetLocale("zh-Hans")
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	tt.Scroll(155, 810, 0, 880)
	frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "成片抽检") {
		t.Fatal(tt.Texts())
	}
	testui.Capture(t, tt, "quality-desktop")
}

func TestTrialReviewer(t *testing.T) {
	requests := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		requests <- string(b)
		io.WriteString(w, `{"content":[{"text":"B"}]}`)
	}))
	defer srv.Close()
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "test-only")
	m := workspaceModel(t)
	t.Cleanup(m.CloseSharing)
	m.own = []provider.ConfiguredAgent{{ID: "writer", ModelID: "abc"}}
	m.SelectAgent("provider:writer")
	m.mu.Lock()
	d := &m.director
	_, g, ok := m.trialSpeaker(m.selectedID)
	if !ok {
		m.mu.Unlock()
		t.Fatal("missing review speaker")
	}
	d.active = "task-private"
	d.Tasks = []workflow.Routine{{ID: d.active, Title: "private-story", Trigger: "now"}}
	d.rememberJudge(d.active, g)
	ctx := m.trialContext(t.Context(), d.active)
	if len(d.judges) != 0 {
		m.mu.Unlock()
		t.Fatal("review approval can be replayed")
	}
	m.mu.Unlock()
	grades := [2]workflow.Quality{{Checked: true, Samples: 24, Still: 87}, {Checked: true, Samples: 24}}
	judge := m.trialJudge("task-private", g)
	if judge(ctx, grades) != "B" {
		t.Fatal("review failed")
	}
	body := <-requests
	if strings.Contains(body, "private-story") || strings.Contains(body, "task-private") || !strings.Contains(body, "87") {
		t.Fatal(body)
	}
	m.mu.Lock()
	m.own[0].ModelID = "replaced"
	m.mu.Unlock()
	if judge(ctx, grades) != "" || len(requests) != 0 {
		t.Fatal("unexpected call after config change")
	}
}

package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"github.com/egoist/mygo/ui"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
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
	_, ff := exec.LookPath("ffmpeg")
	_, probe := exec.LookPath("ffprobe")
	if ff == nil && probe == nil {
		dir, err := m.outputRoot(true)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		for i, step := range []int{2, 4} {
			temp := filepath.Join(t.TempDir(), "sample.mp4")
			filter := []string{"hue=s=0.35,eq=brightness=-0.19", "null"}[i]
			data, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-i", "../../docs/media/video/woody-dailies.mp4", "-t", "3", "-an", "-vf", filter, "-threads", "1", "-c:v", "mpeg4", temp).CombinedOutput()
			if err != nil {
				t.Fatal(err, string(data))
			}
			raw, err := os.ReadFile(temp)
			if err != nil {
				t.Fatal(err)
			}
			r.Steps[step].Output, _, err = workflow.ImportMedia(dir, "video/mp4", raw)
			if err != nil {
				t.Fatal(err)
			}
			r.Steps[step].Digest = fmt.Sprintf("%x", sha256.Sum256(raw))
		}
	}
	d.focus, d.Tasks = r.ID, []workflow.Routine{r}
	tt := ui.NewTester(m.View, 1100, 880)
	tt.SetLocale("zh-Hans")
	tt.SetWindowActive(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	frame := func() { tt.Frame(); tt.Frame(); tt.Frame() }
	frame()
	tt.Scroll(155, 810, 0, 880)
	frame()
	if !strings.Contains(strings.Join(tt.Texts(), " "), "成片抽检") {
		t.Fatal(tt.Texts())
	}
	testui.Capture(t, tt, "quality-desktop")
	if ff == nil && probe == nil {
		clickSave(t, tt, "对比试片")
		waitFor(t, func() bool { tt.Frame(); _, ok := tt.Access("拖动分隔线对比"); return ok })
		frame()
		testui.Capture(t, tt, "compare-desktop")
		clickSave(t, tt, "收起对比")
		if _, ok := tt.Access("拖动分隔线对比"); ok {
			t.Fatal("frames retained")
		}
	}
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

func TestTrialPreviewGrant(t *testing.T) {
	m := workspaceModel(t)
	trustedPair(t, m, true)
	trustedPair(t, m, true)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadDirector()
	devices := m.sharing.host.Devices()
	dev := devices[0]
	s := m.studioFor(dev)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../docs/media/video/woody-dailies.mp4")
	if err != nil {
		t.Fatal(err)
	}
	name, _, err := workflow.ImportMedia(dir, "video/mp4", raw)
	dir.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.add(name, describeStudio(raw), ""); err != nil {
		t.Fatal(err)
	}
	item := s.items[0].Output
	step := workflow.Step{Tool: "video", Output: name, Digest: item.Digest}
	m.director.Tasks = []workflow.Routine{{ID: rand.Text(), State: workflow.Finished, Trigger: "device", Project: m.repoPath, Recipient: planRecipient(dev), CacheScope: "private", Trial: workflow.Trial{A: 1, B: 2, Pick: 1}, Steps: []workflow.Step{step, {Tool: "video"}}}}
	req := link.OutputRead{Motion: true, ID: item.ID, Digest: item.Digest}
	if _, err := m.previewNodeOutput(devices[1], req); err == nil {
		t.Fatal("other device could read take")
	}
	still := req
	still.Motion = false
	if _, err := m.previewNodeOutput(dev, still); err == nil {
		t.Fatal("unexpected preview mode")
	}
	p, err := m.previewNodeOutput(dev, req)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = p.Render(ctx)
	if !p.Current() {
		t.Fatal("missing trial output")
	}
	m.director.Tasks = nil
	if p.Current() {
		t.Fatal("deleted run still readable")
	}
}

package workflow

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemedyScope(t *testing.T) {
	r := Routine{ID: rand.Text(), Trigger: "now", Created: time.Now(), Due: time.Now(), Wired: true, State: Uncertain, Image: stillModel, Aspect: "9:16", Steps: []Step{{Idea: Idea{Tool: "shot", Text: "coast"}, Sampling: Sampling{Seed: 3}}}}
	r.BindCache("project", []int{1})
	r.Diagnose(errors.Join(errMemory, ErrJob))
	p := r.Remedy()
	if p.Kind != ReduceFrame || p.Width != 576 || p.Height != 1024 {
		t.Fatal(p)
	}
	next, err := r.WithRemedy(r.Incident.ID, p.Kind)
	if err != nil || next.State != Waiting || next.Incident.ID != "" || next.stepKey(0) == r.stepKey(0) || r.Steps[0].Sampling.Compact {
		t.Fatal(err, next)
	}
	g := next.Steps[0].Sampling.graph(r.Image, "coast", "", r.Aspect)
	input := g["4"].(object)["inputs"].(object)
	if input["width"] != 288 || input["height"] != 512 || !strings.Contains(next.Steps[0].Sampling.Summary(r.Image, r.Aspect), "288 × 512") {
		t.Fatal(input)
	}
	dir := versionRoot(t, t.TempDir())
	if err := (Journal{Tasks: []Routine{next}}).Save(dir); err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil || !j.Tasks[0].Steps[0].Sampling.Compact {
		t.Fatal(err)
	}
	for i, mutate := range []func(*Routine){
		func(r *Routine) { r.Steps[0].Pending = &Job{ID: "abc"} },
		func(r *Routine) { r.Steps[0].Submitting = true },
		func(r *Routine) { r.Steps[0].Sampling.Control = "model.safetensors" },
		func(r *Routine) { r.Steps[0].Sampling.Compact = true },
		func(r *Routine) { r.Steps = append(r.Steps, Step{Model: SeedanceFrame, Idea: Idea{Tool: "video"}}) },
		func(r *Routine) { r.Incident.Findings[0].Receipt = true },
		func(r *Routine) { r.State = Running },
		func(r *Routine) { r.Budget.Blocked = true },
	} {
		copy := r
		copy.Steps = []Step{r.Steps[0]}
		mutate(&copy)
		if _, err := copy.WithRemedy(r.Incident.ID, p.Kind); err == nil {
			t.Fatalf("unsafe %d", i)
		}
	}
	r.Incident = Incident{}
	r.Steps[0].Sampling = Sampling{LoRA: "a.safetensors", LoRAWeight: 0.7}
	r.Diagnose(graphRejection([]byte(`{"node_errors":{"20":{"errors":[{"type":"value_not_in_list"}]}}}`)))
	next, err = r.WithRemedy(r.Incident.ID, SkipLoRA)
	if err != nil || next.Steps[0].Sampling.LoRA != "" || next.Steps[0].Sampling.LoRAWeight != 0 || r.Steps[0].Sampling.LoRA == "" {
		t.Fatal(err)
	}
}

func TestRemedySilent(t *testing.T) {
	g := canvasSample()
	g.Nodes[3].Trim.Track = Track{Width: 45, Corner: 2, Gain: 10, Voice: Voice{ID: rand.Text(), Gain: 80}}
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.State, r.Trigger = Failed, "device"
	for i := 0; i < len(r.Steps)-1; i++ {
		r.Steps[i].Output = "done"
	}
	r.Diagnose(ErrAudioTrack)
	if r.Remedy().Tracks != 2 {
		t.Fatal(r.Remedy())
	}
	next, err := r.WithRemedy(r.Incident.ID, SilentCut)
	if err != nil || next.Steps[3].Trim.Track != (Track{Width: 45, Corner: 2}) || next.Completed() != r.Completed() || r.Steps[3].Trim.Track.Gain == 0 {
		t.Fatal(err)
	}
}

// Exercise the real ComfyUI adapter through rejection, journal reload,
// explicit user choice and output publication. No render is submitted
// during diagnosis or while the user reads the proposed change.
func TestRemedyResubmission(t *testing.T) {
	var submitted atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/prompt":
			var body struct {
				Prompt map[string]struct {
					Inputs struct {
						Width, Height int
						Text          string
					}
				}
			}
			if json.NewDecoder(q.Body).Decode(&body) != nil {
				t.Error("missing graph")
			}
			n := submitted.Add(1)
			size := body.Prompt["4"].Inputs
			if n > 2 || size.Width != 1024/int(n) || size.Height != 576/int(n) || body.Prompt["2"].Inputs.Text != "coast" {
				t.Error("unreviewed render", n, size)
			}
			fmt.Fprintf(w, `{"prompt_id":"job%d"}`, n)
		case "/history/job1":
			io.WriteString(w, `{"job1":{"status":{"status_str":"error","messages":[["execution_error",{"exception_type":"torch.cuda.OutOfMemoryError"}]]}}}`)
		case "/history/job2":
			io.WriteString(w, `{"job2":{"status":{"completed":true},"outputs":{"9":{"images":[{"filename":"woody_2.png","type":"output"}]}}}}`)
		case "/view":
			if err := png.Encode(w, image.NewRGBA(image.Rect(0, 0, 512, 288))); err != nil {
				t.Error(err)
			}
		default:
			t.Error("unexpected request", q.URL.Path)
			http.NotFound(w, q)
		}
	}))
	defer srv.Close()
	engine := Engine{client: srv.Client(), base: srv.URL}
	dir := versionRoot(t, t.TempDir())
	r := Routine{ID: rand.Text(), Trigger: "now", Created: time.Now(), Due: time.Now(), Wired: true, State: Running, Image: stillModel, Steps: []Step{{Idea: Idea{Tool: "shot", Text: "coast"}, Sampling: Sampling{Seed: 42}}}}
	save := func(v Routine) error { return (Journal{Tasks: []Routine{v}}).Save(dir) }
	if err := Run(t.Context(), dir, &r, engine, save); !errors.Is(err, errMemory) {
		t.Fatal(err)
	}
	r.State = Uncertain
	if err := save(r); err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	next, err := j.Tasks[0].WithRemedy(r.Incident.ID, ReduceFrame)
	if err != nil || submitted.Load() != 1 {
		t.Fatal("changed without approval", err)
	}
	next.Begin()
	if err := Run(t.Context(), dir, &next, engine, save); err != nil || submitted.Load() != 2 || next.Steps[0].Output == "" || next.Steps[0].Sampling.Seed != 42 {
		t.Fatal("recovery", err)
	}
}

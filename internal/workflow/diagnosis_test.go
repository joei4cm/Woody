package workflow

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDiagnosisEvidence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prompt":
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"node_errors":{"5":{"errors":[{"type":"value_not_in_list","message":"private-model"}]}}}`)
		case "/history/receipt":
			io.WriteString(w, `{"receipt":{"status":{"status_str":"error","messages":[["execution_error",{"exception_type":"torch.cuda.OutOfMemoryError","traceback":["private-prompt"]}]]}}}`)
		}
	}))
	defer srv.Close()
	e := Engine{base: srv.URL, client: srv.Client()}
	if _, err := e.Submit(t.Context(), stillModel, "x", nil); diagnose(err) != FaultModel || !errors.Is(err, ErrJob) {
		t.Fatal(err)
	}
	if diagnose(queueFailure([]byte(`[["execution_error",{"inputs":"cuda out of memory"}]]`))) != FaultQueue {
		t.Fatal("untrusted prompt influenced diagnosis")
	}
	r := Routine{ID: rand.Text(), Created: time.Now(), Due: time.Now(), State: Running, Trigger: "now", Image: stillModel, Wired: true, Steps: []Step{{Idea: Idea{Tool: "shot", Text: "first"}, Pending: &Job{ID: "receipt"}}}}
	dir := versionRoot(t, t.TempDir())
	if err := Run(t.Context(), dir, &r, e, func(Routine) error { return nil }); !errors.Is(err, errRejected) || r.Steps[0].Pending != nil {
		t.Fatal(err)
	}
	r.State = Uncertain
	if err := (Journal{Tasks: []Routine{r}}).Save(dir); err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil || j.Tasks[0].Incident != r.Incident {
		t.Fatal(err)
	}
	f := r.Incident.Findings[0]
	if f.Code != FaultMemory || f.Node != 1 || f.Receipt {
		t.Fatal(f)
	}
	raw, _ := json.Marshal(r.Incident)
	if strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "receipt") {
		t.Fatal(string(raw))
	}
	r.Begin()
	if r.Incident != (Incident{}) {
		t.Fatal("stale diagnosis")
	}
}

type brokenPair struct{ trialMedia }

func (e *brokenPair) Result(ctx context.Context, j Job) ([]byte, error) {
	if j.ID == "left" {
		return nil, ErrLocal
	}
	if j.ID == "right" {
		return nil, errors.Join(errRejected, errMemory)
	}
	return e.trialMedia.Result(ctx, j)
}
func TestDiagnosisBothTakes(t *testing.T) {
	g := Canvas{Image: stillModel}
	g.Node(g.Add("shot")).Text = "ice"
	id := g.Add("video")
	g.SetModel(id, xtModel)
	if g.AddTake(id, wanI2V) != nil {
		t.Fatal("take")
	}
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.Begin()
	dir := versionRoot(t, t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	e := &brokenPair{trialMedia{started: make(chan struct{})}}
	if Run(ctx, dir, &r, e, func(Routine) error { return nil }) == nil {
		t.Fatal("two failures expected")
	}
	a, b := r.Incident.Findings[0], r.Incident.Findings[1]
	if !r.Incident.Valid(3) || a.Node != 2 || a.Code != FaultLocal || !a.Receipt || b.Node != 3 || b.Code != FaultMemory || b.Receipt || r.Completed() != 1 {
		t.Fatal(r.Incident)
	}
	for k, v := range map[error]FaultCode{ErrCloudAuth: FaultAuth, ErrCloudQuota: FaultQuota, ErrCloud: FaultCloud, ErrEditor: FaultEditor, ErrStore: FaultStorage, ErrAudioTrack: FaultAudio, ErrCloudTools: FaultTools, ErrOutput: FaultMedia, ErrLocal: FaultLocal} {
		if diagnose(k) != v {
			t.Fatal(k)
		}
	}
}

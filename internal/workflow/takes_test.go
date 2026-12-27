package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type trialMedia struct {
	boardMedia
	video, shot atomic.Int32
	started     chan struct{}
	fail        atomic.Bool
}

func (e *trialMedia) Submit(ctx context.Context, model, prompt string, frame []byte) (Job, error) {
	if model == stillModel {
		e.shot.Add(1)
		return Job{ID: "start"}, nil
	}
	if string(frame) != "start" {
		return Job{}, ErrOutput
	}
	if e.video.Add(1) == 2 {
		close(e.started)
	}
	select {
	case <-ctx.Done():
		return Job{}, ctx.Err()
	case <-e.started:
	}
	id := "left"
	if model == wanI2V {
		id = "right"
	}
	return Job{ID: id, Video: true}, nil
}
func (e *trialMedia) Result(ctx context.Context, j Job) ([]byte, error) {
	if j.ID == "left" && e.fail.Load() {
		return nil, ErrLocal
	}
	return e.boardMedia.Result(ctx, j)
}
func TestParallelTakesRecoverWithoutRepeating(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dir := versionRoot(t, t.TempDir())
	g := Canvas{Image: stillModel}
	g.Node(g.Add("shot")).Text = "a coastal path"
	id := g.Add("video")
	g.SetModel(id, xtModel)
	if err := g.AddTake(id, wanI2V); err != nil {
		t.Fatal(err)
	}
	r, _, err := g.Compile()
	if err != nil || !r.TrialPair(1) {
		t.Fatal(err, r)
	}
	r.ID, r.State, r.Trigger, r.Created, r.Due = rand.Text(), Running, "now", time.Now(), time.Now()
	save := func(v Routine) error { return (Journal{Tasks: []Routine{v}}).Save(dir) }
	e := &trialMedia{started: make(chan struct{})}
	e.fail.Store(true)
	if err := Run(ctx, dir, &r, e, save); !errors.Is(err, ErrLocal) {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	retry := j.Tasks[0]
	done := retry.Steps[2].Output
	if retry.Completed() != 2 || retry.Cursor() != 1 || done == "" || retry.Steps[1].Pending == nil || retry.HasUnconfirmed() {
		t.Fatal(retry)
	}
	e.fail.Store(false)
	if err := Run(ctx, dir, &retry, e, save); err != nil || retry.Cursor() != 3 || e.video.Load() != 2 || e.shot.Load() != 1 || retry.Steps[2].Output != done {
		t.Fatal(err, retry)
	}
	// An unrelated later result cannot bypass the serial cursor.
	retry.Steps[0].Output = ""
	if (Journal{Tasks: []Routine{retry}}).valid() {
		t.Fatal("accepted a gap before a dependency")
	}
}
func TestPairIntentPrecedesPaidSubmission(t *testing.T) {
	r := Routine{Wired: true, State: Running, Steps: []Step{{Idea: Idea{Tool: "video", Text: "a"}, Model: wanT2V}, {Idea: Idea{Tool: "video", Text: "a"}, Model: SeedanceText}}}
	err := Run(t.Context(), versionRoot(t, t.TempDir()), &r, nil, func(x Routine) error {
		if !x.Steps[0].Submitting || !x.Steps[1].Submitting {
			t.Fatal("intent missing")
		}
		return ErrStore
	})
	if !errors.Is(err, ErrStore) || !r.HasUnconfirmed() {
		t.Fatal(err)
	}
}

func twoFrames() Canvas {
	g := Canvas{Image: Soul, Aspect: "9:16"}
	a := g.Add("shot")
	b := g.Add("shot")
	g.Node(a).Text = "dawn"
	g.Node(b).Text = "night"
	v := g.Add("video")
	g.SetModel(v, SeedanceFrame)
	g.Node(v).Inputs = []int{a, b}
	g.Node(v).Text = "day to night"
	g.Selected = v
	return g
}

func TestKeyframesAndFragments(t *testing.T) {
	g := twoFrames()
	first, last, clip := g.Nodes[0].ID, g.Nodes[1].ID, g.Selected
	g.Move(first, 1)
	raw, err := g.Fragment(clip)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "CloudApproved") || strings.Contains(raw, "Pending") {
		t.Fatal(raw)
	}
	var target Canvas
	old := target.Add("md")
	if err := target.InsertFragment(raw); err != nil {
		t.Fatal(err)
	}
	if len(target.Nodes) != 4 || target.Nodes[0].ID != old {
		t.Fatal(target)
	}
	n := target.Node(target.Selected)
	if len(n.Inputs) != 2 || target.Node(n.Inputs[0]).Text != "dawn" || target.Node(n.Inputs[1]).Text != "night" {
		t.Fatal(n)
	}
	prev := target.Clone()
	target.Aspect = "1:1"
	before := target.Clone()
	if target.InsertFragment(raw) == nil || !reflect.DeepEqual(target, before) {
		t.Fatal("aspect conflict mutated destination")
	}
	target = prev
	if err := target.InsertFragment(raw); err != nil || len(target.Nodes) != 7 {
		t.Fatal(err)
	}
	if slices.Contains(target.Node(target.Selected).Inputs, n.Inputs[0]) {
		t.Fatal("cross-fragment wiring")
	}
	g.SetModel(clip, xtModel)
	if !slices.Equal(g.Node(clip).Inputs, []int{first}) {
		t.Fatal(g)
	}
	g.Node(clip).Inputs = []int{first, last}
	if g.ValidDraft() {
		t.Fatal("end accepted for local model")
	}
	g.SetModel(clip, SeedanceFrame)
	g.Node(clip).Inputs = []int{first, first}
	if g.ValidDraft() {
		t.Fatal("duplicate frame")
	}
	g.Node(clip).Inputs = []int{first, last}
	g.Remove(first)
	if len(g.Node(clip).Inputs) != 0 {
		t.Fatal("end promoted to first")
	}
}

func TestCloudFirstAndLastFrame(t *testing.T) {
	g := twoFrames()
	r, _, err := g.Compile()
	if err != nil || !r.UploadEnd() {
		t.Fatal(err)
	}
	dir := versionRoot(t, t.TempDir())
	for i := range 2 {
		s := &r.Steps[i]
		s.Output, err = s.publish(dir, ".png", []byte(cloudPNG(t)))
		if err != nil {
			t.Fatal(err)
		}
	}
	r.State, r.CloudApproved = Running, true
	issued := 0
	c := Cloud{}.WithHiggsfield("test-only")
	c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/files/generate-upload-url":
			issued++
			return cloudResponse(200, fmt.Sprintf(`{"upload_url":"https://cdn.example.org/upload","public_url":"https://cdn.example.org/%d"}`, issued))
		case "/upload":
			if req.Header.Get("Authorization") != "" {
				t.Fatal("leaked auth")
			}
			return cloudResponse(204, "")
		case "/bytedance/seedance-2.0/image-to-video":
			var body bytes.Buffer
			if _, err := body.ReadFrom(req.Body); err != nil {
				t.Fatal(err)
			}
			var v map[string]any
			if json.Unmarshal(body.Bytes(), &v) != nil || v["image_url"] != "https://cdn.example.org/1" || v["end_image_url"] != "https://cdn.example.org/2" {
				t.Fatal(body.String())
			}
			return cloudResponse(200, `{"request_id":"pair"}`)
		case "/requests/pair/status":
			return cloudResponse(503, "offline")
		default:
			t.Fatal(req.URL.Path)
			return nil, ErrCloud
		}
	})
	save := func(Routine) error { return nil }
	for range 2 {
		if err := Run(t.Context(), dir, &r, Local().WithCloud(c), save); !errors.Is(err, ErrCloud) || issued != 2 || r.Steps[2].Pending == nil {
			t.Fatal(err, issued)
		}
	}
}

func TestTakeGroupingStableAcrossRecovery(t *testing.T) {
	r := Routine{Wired: true}
	for _, model := range []string{wanT2V, SeedanceText, wanT2V, SeedanceText} {
		r.Steps = append(r.Steps, Step{Idea: Idea{Tool: "video", Text: "sunset"}, Model: model})
	}
	r.Steps[0].Output = "already.mp4"
	for i := range r.Steps {
		if r.TrialPair(i) != (i%2 == 0) {
			t.Fatalf("unstable group at %d", i)
		}
	}
}

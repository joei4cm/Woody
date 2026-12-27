package workflow

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIncrementalRendering(t *testing.T) {
	t.Setenv("WOODY_COMFY_MODELS", "")
	var frame bytes.Buffer
	if err := png.Encode(&frame, image.NewRGBA(image.Rect(0, 0, 16, 9))); err != nil {
		t.Fatal(err)
	}
	movie := []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00isommp42\x00\x00\x00\x09mdatX\x00\x00\x00\x09moovY")
	var posts, uploads, polls, revision atomic.Int32
	var fallback, unavailable atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/api/experiment/models/checkpoints", "/experiment/models/checkpoints":
			if unavailable.Load() || fallback.Load() && strings.HasPrefix(req.URL.Path, "/api/") {
				http.NotFound(w, req)
				return
			}
			fmt.Fprintf(w, `[{"name":%q,"pathIndex":0,"modified":10,"created":4,"size":600},{"name":%q,"pathIndex":0,"modified":20,"created":4,"size":700}]`, stillModel, xtModel)
		case "/api/experiment/models/loras":
			fmt.Fprintf(w, `[{"name":"ink.safetensors","pathIndex":0,"modified":%d,"size":90}]`, revision.Load()+1)
		case "/upload/image":
			file, h, err := req.FormFile("image")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			file.Close()
			uploads.Add(1)
			json.NewEncoder(w).Encode(object{"name": h.Filename, "type": "input"})
		case "/prompt":
			posts.Add(1)
			var body struct {
				Prompt map[string]struct {
					Class string `json:"class_type"`
				}
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			id := "png"
			if body.Prompt["9"].Class == "SaveVideo" {
				id = "mp4"
			}
			json.NewEncoder(w).Encode(object{"prompt_id": id})
		case "/history/png", "/history/mp4":
			polls.Add(1)
			id := strings.TrimPrefix(req.URL.Path, "/history/")
			fmt.Fprintf(w, `{"%s":{"status":{"completed":true},"outputs":{"9":{"images":[{"type":"output","filename":"woody_preview.%s"}]}}}}`, id, id)
		case "/view":
			if strings.HasSuffix(req.URL.Query().Get("filename"), ".png") {
				w.Write(frame.Bytes())
			} else {
				w.Write(movie)
			}
		default:
			t.Error("unexpected engine request", req.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	engine := Local()
	engine.base = server.URL
	dir := versionRoot(t, t.TempDir())
	var tasks []Routine
	compile := func(scope string, clip bool) Routine {
		t.Helper()
		g := Canvas{Image: stillModel}
		shot := g.Add("shot")
		g.Node(shot).Text = "first light"
		g.Node(shot).Sampling = Sampling{LoRA: "ink.safetensors", LoRAWeight: .5}
		ids := []int{101}
		if clip {
			g.SetModel(g.Add("video"), xtModel)
			ids = append(ids, 202)
		}
		r, _, err := g.Compile()
		if err != nil {
			t.Fatal(err)
		}
		r.ID, r.Created, r.Due, r.State, r.Trigger = rand.Text(), time.Now(), time.Now(), Running, "now"
		r.BindCache(scope, ids)
		return r
	}
	render := func(r Routine, wantPosts, wantHits int) Routine {
		t.Helper()
		before := posts.Load()
		if err := RunCached(t.Context(), dir, &r, engine, CacheFor(tasks, r.CacheScope), func(Routine) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if got := int(posts.Load() - before); got != wantPosts || r.CacheHits() != wantHits {
			t.Fatalf("got %d submissions and %d hits, want %d and %d", got, r.CacheHits(), wantPosts, wantHits)
		}
		r.Finish(time.Now())
		tasks = append([]Routine{r}, tasks...)
		return r
	}
	still := render(compile("board", false), 1, 0)
	full := compile("board", true)
	if still.Steps[0].Sampling.Seed <= 0 || still.Steps[0].Sampling.Seed != full.Steps[0].Sampling.Seed || !slices.Equal(CacheFor(tasks, full.CacheScope).Estimate(full), []bool{true, false}) {
		t.Fatal("unstable seed or branch estimate")
	}
	clip := render(full, 1, 1)
	if clip.Steps[0].Output != still.Steps[0].Output || uploads.Load() != 1 {
		t.Fatal("did not use the committed image")
	}
	if err := (Journal{Tasks: tasks[:1]}).Save(dir); err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	tasks = j.Tasks // Recover using only the newer task's retained references.
	fallback.Store(true)
	render(compile("board", true), 0, 2)
	if uploads.Load() != 1 || polls.Load() != 2 {
		t.Fatal("cached task touched GPU")
	}
	pending := compile("board", false)
	pending.Steps[0].Pending = &Job{ID: "png"}
	render(pending, 0, 0)
	if polls.Load() != 3 {
		t.Fatal("receipt bypassed by a cached output")
	}
	render(compile("other-board", true), 2, 0)
	edited := compile("board", true)
	edited.Steps[1].Sampling.Motion = 34
	render(edited, 1, 1)
	rerolled := compile("board", true)
	rerolled.Steps[0].Sampling.Seed = 1 + rerolled.Steps[0].Sampling.Seed%((1<<52)-1)
	render(rerolled, 2, 0)
	restored := render(compile("board", true), 0, 2)
	if err := dir.Remove(restored.Steps[1].Output); err != nil {
		t.Fatal(err)
	}
	render(compile("board", true), 1, 1)
	revision.Add(1) // A same-name LoRA changed, but the mock returns identical pixels.
	updated := render(compile("board", true), 2, 0)
	if err := dir.WriteFile(updated.Steps[0].Output, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	render(compile("board", false), 1, 0)
	unavailable.Store(true)
	render(compile("board", true), 2, 0)
}

func TestModelCacheLocalFallback(t *testing.T) {
	base := t.TempDir()
	t.Setenv("WOODY_COMFY_MODELS", base)
	dir := versionRoot(t, base)
	if err := dir.Mkdir("controlnet", 0700); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile("controlnet/edge.safetensors", []byte("weights"), 0600); err != nil {
		t.Fatal(err)
	}
	v := modelVersions{}
	first := v.lookup(t.Context(), "controlnet", "edge.safetensors")
	if first == "" || v.lookup(t.Context(), "controlnet", "../edge.safetensors") != "" {
		t.Fatal("local identity or root boundary")
	}
	if err := dir.WriteFile("controlnet/edge.safetensors", []byte("different weights"), 0600); err != nil {
		t.Fatal(err)
	}
	if first == v.lookup(t.Context(), "controlnet", "edge.safetensors") {
		t.Fatal("same-name replacement missed")
	}
}

func TestIncrementalWiringAndReference(t *testing.T) {
	g := canvasSample()
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.BindCache("board", []int{1, 2, 3, 4, 5})
	cache := Cache{}
	for i := range r.Steps {
		s := &r.Steps[i]
		s.CacheKey = r.stepKey(i)
		s.Digest = digest([]byte("identical output"))
		cache[s.CacheKey] = cacheItem{digest: s.Digest}
	}
	check := func(want ...bool) {
		t.Helper()
		if got := cache.Estimate(r); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	check(true, true, true, true, true)
	slices.Reverse(r.Steps[4].Inputs)
	check(true, true, true, true, false)
	slices.Reverse(r.Steps[4].Inputs)
	r.Steps[3].Inputs[0] = 0
	check(true, true, true, false, false)
	r.Steps[3].Inputs[0] = 1
	r.Steps[1].Reference.Digest = digest([]byte("new frame"))
	check(true, false, true, false, false)
	r.Aspect = "1:1"
	check(false, false, false, false, false)
}

func TestCacheVerifiesGuidanceAndJournal(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	ref, err := Identify(dir, versionPNG(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	g := Canvas{Image: stillModel}
	id := g.Add("shot")
	g.Node(id).Text = "ocean"
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	s := &r.Steps[0]
	s.Sampling = Sampling{Control: "edge.safetensors", ControlWeight: 1}
	s.Reference = ref
	r.BindCache("room", []int{id})
	models := modelVersions{folders: map[string]map[string]string{
		"checkpoints": {stillModel: "v1"},
		"controlnet":  {"edge.safetensors": "v1"},
	}}
	out, err := Identify(dir, versionPNG(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	cache := Cache{r.stepKey(0): {out.Name, out.Digest, models.revision(t.Context(), r, 0)}}
	if !cache.reuse(t.Context(), dir, &r, 0, &models) {
		t.Fatal("valid guidance rejected")
	}
	if err = dir.WriteFile(ref.Name, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	s.Output, s.Digest = "", ""
	if cache.reuse(t.Context(), dir, &r, 0, &models) {
		t.Fatal("changed reference file reused")
	}
	s.Text = "different prompt"
	s.Pending = &Job{ID: "recover"}
	r.checkCache()
	if r.CacheScope != "" || s.CacheKey != "" || s.Pending == nil || s.Pending.ID != "recover" {
		t.Fatal("invalid journal metadata accepted or receipt lost")
	}
}

package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"woody/internal/extensions"
)

type cloudHTTP func(*http.Request) (*http.Response, error)

func (f cloudHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func cloudResponse(code int, s string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(s))}, nil
}
func cloudPNG(t *testing.T) string {
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, 16, 9))); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
func TestCloudReceiptsIncrementalAndPrivacy(t *testing.T) {
	ctx := t.Context()
	dir := versionRoot(t, t.TempDir())
	var g Canvas
	shot := g.Add("shot")
	g.Image = Soul
	g.Node(shot).Text = "coast"
	clip := g.Add("video")
	g.SetModel(clip, SeedanceFrame)
	g.Node(clip).Text = "pan"
	g.Node(clip).Sampling = Sampling{Seconds: 8, Resolution: "1080p"}
	g.Aspect = "9:16"
	create := func() Routine {
		r, _, err := g.Compile()
		if err != nil {
			t.Fatal(err)
		}
		r.ID, r.Created, r.Due, r.State, r.Trigger = rand.Text(), time.Now(), time.Now(), Running, "now"
		r.BindCache("main", []int{shot, clip})
		r.CacheOwner = r.CacheScope
		return r
	}
	pic := cloudPNG(t)
	movie := "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00isommp42\x00\x00\x00\x09mdatX\x00\x00\x00\x09moovY"
	submissions, uploads, polls := 0, 0, 0
	c := Cloud{}.WithHiggsfield("Key fake-token")
	c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "api.higgsfield.ai" {
			if req.Header.Get("Authorization") != "Key fake-token" {
				t.Fatal("missing auth")
			}
		} else if req.URL.Host != "static.example.org" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected host or leaked auth")
		}
		var input map[string]any
		if req.Method == "POST" {
			if json.NewDecoder(req.Body).Decode(&input) != nil {
				t.Fatal("invalid body")
			}
		}
		switch req.Method + " " + req.URL.Path {
		case "POST /higgsfield-ai/soul/v2/standard":
			submissions++
			if len(input) != 2 || input["aspect_ratio"] != "9:16" || input["prompt"] != "coast" {
				t.Fatal(input)
			}
			return cloudResponse(200, `{"request_id":"abc","status_url":"https://127.0.0.1/evil"}`)
		case "GET /requests/abc/status":
			polls++
			if polls == 1 {
				return cloudResponse(503, "offline")
			}
			return cloudResponse(200, `{"status":"completed","images":[{"url":"https://static.example.org/pic?secret=abc"}]}`)
		case "GET /pic":
			return cloudResponse(200, pic)
		case "POST /files/generate-upload-url":
			return cloudResponse(200, `{"upload_url":"https://static.example.org/upload?token=secret","public_url":"https://static.example.org/key","upload_headers":{"x-amz-meta-test":"yes","Authorization":"deny"}}`)
		case "PUT /upload":
			uploads++
			b, _ := io.ReadAll(req.Body)
			if req.Header.Get("x-amz-meta-test") != "yes" || string(b) != pic {
				t.Fatal("bad frame or headers")
			}
			return cloudResponse(204, "")
		case "POST /bytedance/seedance-2.0/image-to-video":
			submissions++
			if input["aspect_ratio"] != nil || input["duration"] != float64(8) || input["resolution"] != "1080p" || input["image_url"] != "https://static.example.org/key" || input["generate_audio"] != false {
				t.Fatal(input)
			}
			return cloudResponse(200, `{"request_id":"vid"}`)
		case "GET /requests/vid/status":
			return cloudResponse(200, `{"status":"completed","video":{"url":"https://static.example.org/movie"}}`)
		case "GET /movie":
			return cloudResponse(200, movie)
		default:
			t.Fatal(req.URL.Path)
			return nil, ErrCloud
		}
	})
	engine := Local().WithCloud(c)
	save := func(r Routine) error {
		b, _ := json.Marshal(r)
		if bytes.Contains(b, []byte("secret")) || bytes.Contains(b, []byte("fake-token")) || bytes.Contains(b, []byte("https:")) {
			t.Fatal("sensitive journal")
		}
		return (Journal{Tasks: []Routine{r}}).Save(dir)
	}
	r := create()
	if err := Run(ctx, dir, &r, engine, save); !errors.Is(err, ErrPlan) || submissions != 0 {
		t.Fatal("missing approval guard", err)
	}
	r.CloudApproved = true
	if err := Run(ctx, dir, &r, engine, save); !errors.Is(err, ErrCloud) {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil || len(j.Tasks) != 1 || j.Tasks[0].Steps[0].Pending == nil {
		t.Fatal("lost receipt", err)
	}
	r = j.Tasks[0]
	r.State = Running
	if err := Run(ctx, dir, &r, engine, save); err != nil {
		t.Fatal(err)
	}
	if submissions != 2 || polls != 2 || uploads != 1 {
		t.Fatal(submissions, polls, uploads)
	}
	r.Finish(time.Now())
	var idx CacheIndex
	if !idx.Record(dir, r) {
		t.Fatal("missing cache")
	}
	fork := create()
	fork.CloudApproved = true
	fork.CacheOwner = digest([]byte("branch"))
	if err := RunCached(ctx, dir, &fork, engine, idx.Lookup(r.CacheScope, []string{fork.CacheOwner, r.CacheOwner}), save); err != nil || fork.CacheHits() != 2 || submissions != 2 || uploads != 1 {
		t.Fatal(err, fork.CacheHits(), submissions)
	}
	fork = create()
	fork.Steps[1].Sampling.Seconds = 12
	if hits := idx.Lookup(r.CacheScope, []string{r.CacheOwner}).Estimate(fork); !slices.Equal(hits, []bool{true, false}) {
		t.Fatal(hits)
	}
	raw, err := r.Template()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := ParseTemplate(raw)
	if err != nil || decoded.CloudApproved || decoded.Steps[1].Sampling.Seconds != 8 {
		t.Fatal("template leaked approval or lost settings", err)
	}
}

type fakeTap struct {
	tools []extensions.Tool
	call  func(string, map[string]string) (json.RawMessage, error)
}

func (f fakeTap) Tools(context.Context) ([]extensions.Tool, error) { return f.tools, nil }
func (f fakeTap) Invoke(_ context.Context, name string, args map[string]string) (json.RawMessage, error) {
	return f.call(name, args)
}
func TestCloudTapNowDiscoveryAndResume(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"prompt":{"type":"string"},"aspectRatio":{"type":"string"},"model":{"type":"string","enum":["test-1","bad model"]}},"required":["prompt","model"]}`)
	catalog := []extensions.Tool{
		{Name: "generate_image", InputSchema: schema},
		{Name: "delete_canvas", InputSchema: schema},
		{Name: "generate_video", InputSchema: json.RawMessage(`{"type":"object","properties":{"prompt":{"type":"string"}},"required":["prompt","token"]}`)},
		{Name: "get_task_status", InputSchema: json.RawMessage(`{"type":"object","properties":{"task_id":{"type":"string"}},"required":["task_id"]}`)},
	}
	steps := 0
	client := fakeTap{catalog, func(name string, args map[string]string) (json.RawMessage, error) {
		steps++
		switch name {
		case "generate_image":
			if steps != 1 || args["model"] != "test-1" || args["prompt"] != "ocean" || args["aspectRatio"] != "1:1" {
				t.Fatal(name, args)
			}
			return json.RawMessage(`{"structuredContent":{"task_id":"receipt","status":"queued"}}`), nil
		case "get_task_status":
			if args["task_id"] != "receipt" || len(args) != 1 {
				t.Fatal(args)
			}
			return json.RawMessage(`{"content":[{"type":"text","text":"{\"status\":\"completed\",\"outputs\":[{\"image_url\":\"https://static.example.org/result\"}]}"}]}`), nil
		default:
			t.Fatal(name)
			return nil, ErrCloud
		}
	}}
	ctx := t.Context()
	name := "TapNow.plus · Image · test-1"
	c, err := (Cloud{}).discoverTap(ctx, client, true)
	if err != nil || !slices.Equal(c.Models(), []string{name}) {
		t.Fatal(c.Models(), err)
	}
	pic := cloudPNG(t)
	c.transport = cloudHTTP(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "static.example.org" {
			t.Fatal("unexpected origin")
		}
		return cloudResponse(200, pic)
	})
	s := Step{Idea: Idea{Tool: "shot"}}
	sub, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, err := c.generate(sub, &s, name, "ocean", nil, nil, "1:1", func() error { cancel(); return nil }); !errors.Is(err, context.Canceled) || s.Pending == nil {
		t.Fatal(err)
	}
	b, err := c.generate(ctx, &s, name, "ocean", nil, nil, "1:1", func() error { t.Fatal("resubmitted"); return nil })
	if err != nil || string(b) != pic || steps != 2 {
		t.Fatal(err, steps)
	}
	if _, err := c.discoverTap(ctx, fakeTap{tools: catalog[1:]}, false); !errors.Is(err, ErrCloudTools) {
		t.Fatal("unsafe tool was bound")
	}
}
func TestCloudBoundaries(t *testing.T) {
	for _, raw := range []string{"file:///tmp/a", "http://example.com", "https://100.100.100.100", "https://10.1.2.3", "https://[::ffff:127.0.0.1]/", "https://169.254.169.254", "https://[fc00::1]/", "https://bad@x.example", "https://x.example:8443", "https://machine.local/"} {
		if cloudURL(raw) {
			t.Fatal(raw)
		}
	}
	if _, err := Local().Submit(t.Context(), Soul, "coast", nil); err == nil {
		t.Fatal("cloud escaped to local")
	}
	if _, err := (Sampling{}).API(Soul, "coast", ""); err == nil {
		t.Fatal("local export")
	}
	if len(ModelsFor((Cloud{}).WithHiggsfield("test").Models(), true)) > 0 {
		t.Fatal("local editor offered cloud")
	}
	for _, s := range []Sampling{{Seconds: 16}, {Resolution: "4k"}, {Steps: 17}, {Negative: "hidden"}, {LoRA: "x.safetensors"}} {
		if s.Valid(SeedanceText, "") {
			t.Fatal(s)
		}
	}
	var g Canvas
	id := g.Add("video")
	g.SetModel(id, SeedanceText)
	g.Node(id).Text = "waves"
	l, r := g.Clone(), g.Clone()
	l.Node(id).Sampling.Seconds = 9
	r.Node(id).Sampling.Resolution = "480p"
	merged, bad := MergeCanvas(g, l, r)
	if len(bad) > 0 || merged.Node(id).Sampling.Seconds != 9 || merged.Node(id).Sampling.Resolution != "480p" {
		t.Fatal("lost cloud settings")
	}
	if _, _, err := merged.Compile(); err != nil {
		t.Fatal(err)
	}
}

func TestCloudSchemaLimitsAndDownloadErrors(t *testing.T) {
	client := fakeTap{tools: []extensions.Tool{{Name: "tapnow.generateMedia", InputSchema: json.RawMessage(`{"type":"object","properties":{"prompt":{"type":"string"},"media_type":{"type":"string","enum":["video"]},"aspect_ratio":{"type":"string","enum":["16:9"]}},"required":["prompt","media_type"]}`)}}, call: func(name string, args map[string]string) (json.RawMessage, error) {
		if name != "tapnow.generateMedia" || args["media_type"] != "video" || args["aspect_ratio"] != "16:9" {
			t.Fatal(name, args)
		}
		return json.RawMessage(`{"structuredContent":{"url":"https://app.tapnow.ai/board","data":{"video_urls":["https://cdn.example.org/video.mp4"]}}}`), nil
	}}
	c, err := (Cloud{}).discoverTap(t.Context(), client, false)
	model := "TapNow.ai · Video"
	if err != nil || !slices.Equal(c.Models(), []string{model}) {
		t.Fatal(err, c.Models())
	}
	s := Step{Idea: Idea{Tool: "video", Text: "pan"}, Model: model}
	r := Routine{Steps: []Step{s}, Aspect: "1:1"}
	if c.Ready(r) {
		t.Fatal("unsupported ratio accepted")
	}
	r.Aspect = ""
	if !c.Ready(r) {
		t.Fatal("valid aspect blocked")
	}
	calls := 0
	c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "cdn.example.org" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected URL or credentials")
		}
		resp, _ := cloudResponse(302, "")
		resp.Header.Set("Location", "https://other.example.org")
		return resp, nil
	})
	if _, err := c.generate(t.Context(), &s, model, s.Text, nil, nil, "", func() error { return nil }); !errors.Is(err, ErrCloud) || calls != 1 {
		t.Fatal(err, calls)
	}
	for code, want := range map[int]error{401: ErrCloudAuth, 402: ErrCloudQuota, 429: ErrCloudQuota, 503: ErrCloud, 200: ErrOutput} {
		c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) { return cloudResponse(code, "<html>invalid</html>") })
		if _, err := c.download(t.Context(), "https://static.example.org/file", false); !errors.Is(err, want) {
			t.Fatal(code, err)
		}
	}
}

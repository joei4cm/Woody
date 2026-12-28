package workflow

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A local ComfyUI instance with built-in nodes. No proxy, redirect, CLI,
// arbitrary graph, remote URL, or node name supplied by a model.
type Engine struct {
	cloud    Cloud
	update   func(Progress)
	track    bool
	clientID string
	base     string
	client   *http.Client
}

func Local() Engine {
	return Engine{base: "http://127.0.0.1:8188", client: &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var ErrLocal = errors.New("ComfyUI unavailable")
var ErrJob = errors.New("ComfyUI job rejected or failed")
var errRejected = errors.Join(ErrJob, errors.New("failed in queue"))
var ErrOutput = errors.New("invalid media output")
var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")

const MaxPNG = 16 << 20
const MaxMP4 = 96 << 20

func (e Engine) request(ctx context.Context, path, typ string, body io.Reader, limit int64) ([]byte, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	r, err := http.NewRequestWithContext(ctx, method, e.base+path, body)
	if err != nil {
		return nil, ErrLocal
	}
	if typ != "" {
		r.Header.Set("Content-Type", typ)
	}
	res, err := e.client.Do(r)
	if err != nil {
		return nil, ErrLocal
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		if path == "/prompt" && res.StatusCode == 400 {
			data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
			return nil, graphRejection(data)
		}
		return nil, ErrJob
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, ErrOutput
	}
	return b, nil
}

func (e Engine) Models(ctx context.Context) ([]string, error) {
	b, err := e.request(ctx, "/models/checkpoints", "", nil, 1<<20)
	if err != nil {
		return nil, err
	}
	var models []string
	if json.Unmarshal(b, &models) != nil {
		return nil, ErrLocal
	}
	models = slices.DeleteFunc(models, func(m string) bool { return !validModel(m) })
	slices.Sort(models)
	return models, nil
}

func validModel(s string) bool {
	return !slices.Contains(strings.Split(strings.ReplaceAll(s, "\\", "/"), "/"), "..") && len(s) < 512 && strings.HasSuffix(strings.ToLower(s), ".safetensors") && !strings.ContainsAny(s, "\x00\r\n:") && filepath.IsLocal(filepath.FromSlash(strings.ReplaceAll(s, "\\", "/")))
}

// Re-encode selected frames to avoid uploading metadata or trailing data.
func Frame(b []byte) ([]byte, error) {
	if len(b) > MaxPNG {
		return nil, ErrOutput
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 8<<20 {
		return nil, ErrOutput
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ErrOutput
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil || out.Len() > MaxPNG {
		return nil, ErrOutput
	}
	return out.Bytes(), nil
}

type Job struct {
	ID    string
	Video bool
}

func (e Engine) Submit(ctx context.Context, model, prompt string, frame []byte) (Job, error) {
	return e.SubmitSample(ctx, model, prompt, frame, Sampling{}, "")
}
func (e Engine) SubmitSample(ctx context.Context, model, prompt string, frame []byte, s Sampling, aspect string) (Job, error) {
	if IsCloud(model) || !s.Valid(model, aspect) {
		return Job{}, ErrJob
	}
	p := VideoProfile(model)
	video := p.Name != ""
	empty := strings.TrimSpace(prompt) == ""
	if len(prompt) > 8192 || (!video && (!IsImage(model) || (frame != nil) != s.UsesFrame() || empty)) ||
		video && ((frame == nil) != p.TextOnly || p.TextOnly && empty || !p.Wan && prompt != "") {
		return Job{}, ErrJob
	}
	s.Pin()
	name := ""
	if frame != nil {
		var data []byte
		var err error
		if s.UsesFrame() {
			data, err = GuidedFrame(frame, aspect, s.Mask)
		} else {
			data, err = Frame(frame)
		}
		if err != nil {
			return Job{}, err
		}
		name = "woody-" + rand.Text() + ".png"
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		f, err := form.CreateFormFile("image", name)
		if err != nil {
			return Job{}, err
		}
		if _, err = f.Write(data); err != nil {
			return Job{}, err
		}
		if err = form.Close(); err != nil {
			return Job{}, err
		}
		e.stage(StageUpload)
		b, err := e.request(ctx, "/upload/image", form.FormDataContentType(), &buf, 4096)
		if err != nil {
			return Job{}, err
		}
		var r struct{ Name, Type, Subfolder string }
		if json.Unmarshal(b, &r) != nil || r.Name != name || r.Type != "input" || r.Subfolder != "" {
			return Job{}, ErrJob
		}
	}
	graph := s.graph(model, prompt, name, aspect)
	body := object{"prompt": graph}
	if e.clientID != "" {
		body["client_id"] = e.clientID
	}
	data, err := json.Marshal(body)
	if err != nil {
		return Job{}, err
	}
	e.stage(StageSubmit)
	b, err := e.request(ctx, "/prompt", "application/json", bytes.NewReader(data), 1<<20)
	if err != nil {
		return Job{}, err
	}
	var r struct {
		ID string `json:"prompt_id"`
	}
	if json.Unmarshal(b, &r) != nil || !idPattern.MatchString(r.ID) {
		return Job{}, ErrJob
	}
	return Job{ID: r.ID, Video: video}, nil
}

type output struct{ Filename, Subfolder, Type string }
type history struct {
	Status struct {
		Status    string          `json:"status_str"`
		Messages  json.RawMessage `json:"messages"`
		Completed bool
	}
	Outputs map[string]struct {
		Images []output
		Videos []output
	}
}

// Poll only the acknowledged ID. An empty history means queued/running.
// A retry never repeats the potentially expensive POST.
func (e Engine) Result(ctx context.Context, j Job) ([]byte, error) {
	if !idPattern.MatchString(j.ID) {
		return nil, ErrJob
	}
	b, err := e.request(ctx, "/history/"+j.ID, "", nil, 2<<20)
	if err != nil {
		return nil, err
	}
	var rows map[string]history
	if json.Unmarshal(b, &rows) != nil {
		return nil, ErrOutput
	}
	row, ok := rows[j.ID]
	if !ok {
		return nil, nil
	}
	if row.Status.Status == "error" {
		return nil, queueFailure(row.Status.Messages)
	}
	if !row.Status.Completed {
		return nil, nil
	}
	out := row.Outputs["9"]
	files := append(out.Images, out.Videos...)
	if len(files) != 1 {
		return nil, ErrOutput
	}
	file := files[0]
	ext, limit := ".png", int64(MaxPNG)
	if j.Video {
		ext, limit = ".mp4", MaxMP4
	}
	if file.Type != "output" || file.Subfolder != "" || !strings.HasPrefix(file.Filename, "woody_") || strings.ContainsAny(file.Filename, "/\\\x00") || !strings.HasSuffix(file.Filename, ext) {
		return nil, ErrOutput
	}
	e.stage(StageReceive)
	b, err = e.request(ctx, "/view?"+url.Values{"type": {"output"}, "filename": {file.Filename}}.Encode(), "", nil, limit)
	if err != nil {
		return nil, err
	}
	if !j.Video {
		return Frame(b)
	}
	if !completeMP4(b) {
		return nil, ErrOutput
	}
	return b, nil
}

// Check top-level ISO BMFF box boundaries before publishing a download.
// This catches a header-only response or a cut-off movie, not codec errors.
func completeMP4(b []byte) bool {
	if len(b) < 24 || string(b[4:8]) != "ftyp" {
		return false
	}
	var movie, data bool
	for len(b) > 0 {
		if len(b) < 8 {
			return false
		}
		size := uint64(binary.BigEndian.Uint32(b))
		header := uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return false
			}
			size = binary.BigEndian.Uint64(b[8:])
			header = 16
		}
		if size < header || size > uint64(len(b)) {
			return false
		}
		switch string(b[4:8]) {
		case "moov":
			movie = movie || size > header
		case "mdat":
			data = data || size > header
		}
		b = b[size:]
	}
	return movie && data
}

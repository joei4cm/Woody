package workflow

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"woody/internal/extensions"
)

type tapClient interface {
	Tools(context.Context) ([]extensions.Tool, error)
	Invoke(context.Context, string, map[string]string) (json.RawMessage, error)
}
type tapConnection struct {
	client tapClient
	names  []string
	models map[string]tapTool
	status tapTool
}
type tapTool struct {
	name, prompt, aspect, id string
	ratios                   []string
	fixed                    map[string]string
}
type tapParam struct {
	Type string
	Enum []string
}

func (c Cloud) WithoutTapNow() Cloud { c.tap = nil; return c }
func (c Cloud) ConnectTapNow(ctx context.Context, plus bool) (Cloud, error) {
	client, err := extensions.TapNowConnector(plus)
	if err != nil {
		return c, err
	}
	return c.discoverTap(ctx, client, plus)
}

// Only bind generation and read-only receipt operations with a schema we
// can satisfy. Never choose an arbitrary default from a paid model enum.
func (c Cloud) discoverTap(ctx context.Context, client tapClient, plus bool) (Cloud, error) {
	tools, err := client.Tools(ctx)
	if err != nil {
		return c, ErrCloudAuth
	}
	provider := "TapNow.ai"
	if plus {
		provider = "TapNow.plus"
	}
	tap := &tapConnection{client: client, models: map[string]tapTool{}}
	for _, spec := range tools {
		var schema struct {
			Type       string
			Properties map[string]json.RawMessage
			Required   []string
		}
		if json.Unmarshal(spec.InputSchema, &schema) != nil || schema.Type != "object" {
			continue
		}
		field := func(names ...string) (string, []string) {
			for _, key := range names {
				var p tapParam
				if json.Unmarshal(schema.Properties[key], &p) == nil && p.Type == "string" {
					return key, p.Enum
				}
			}
			return "", nil
		}
		supported := func(keys ...string) bool {
			for _, name := range schema.Required {
				if !slices.Contains(keys, name) {
					return false
				}
			}
			return true
		}
		t := tapTool{name: spec.Name}
		kind := ""
		key := strings.NewReplacer("_", "", "-", "", ".", "").Replace(strings.ToLower(spec.Name))
		switch strings.TrimPrefix(key, "tapnow") {
		case "gettask", "gettaskstatus", "checktaskstatus", "getgenerationstatus", "getjobstatus", "getgeneration", "getresult", "gettaskresult", "querytask":
			t.id, _ = field("task_id", "taskId", "job_id", "jobId", "generation_id", "generationId", "request_id", "id")
			if t.id != "" && supported(t.id) && tap.status.name == "" {
				tap.status = t
			}
			continue
		case "generateimage", "generateimages", "imagegenerate", "texttoimage", "createimage", "imagegeneration", "createimagegeneration":
			kind = "Image"
		case "generatevideo", "videogenerate", "texttovideo", "createvideo", "videogeneration", "createvideogeneration":
			kind = "Video"
		case "generatemedia", "generate", "creategeneration":
		default:
			continue
		}
		t.prompt, _ = field("prompt", "text", "description")
		t.aspect, t.ratios = field("aspect_ratio", "aspectRatio", "ratio")
		model, choices := field("model", "model_id", "modelId", "model_name", "modelName")
		format, types := field("media_type", "mediaType", "type", "output_type")
		if t.prompt == "" || !supported(t.prompt, t.aspect, model, format) || kind == "" && format == "" || slices.Contains(schema.Required, model) && len(choices) == 0 {
			continue
		}
		if len(choices) == 0 {
			choices = []string{""}
		}
		for _, media := range []string{"Image", "Video"} {
			if kind != "" && kind != media {
				continue
			}
			for _, choice := range choices {
				name := provider + " · " + media
				args := map[string]string{}
				if choice != "" {
					name += " · " + choice
					args[model] = choice
				}
				if format != "" && (kind == "" || slices.Contains(schema.Required, format)) {
					typ := strings.ToLower(media)
					if len(types) > 0 && !slices.Contains(types, typ) {
						continue
					}
					args[format] = typ
				}
				if !IsCloud(name) || len(tap.names) >= 32 || tap.models[name].name != "" {
					continue
				}
				t.fixed = args
				tap.names = append(tap.names, name)
				tap.models[name] = t
			}
		}
	}
	if len(tap.names) == 0 {
		return c, ErrCloudTools
	}
	slices.Sort(tap.names)
	c.tap = tap
	return c, nil
}

type tapResult struct{ url, id, status string }

// Only inspect media-shaped fields. Arbitrary text, prompts,
// thumbnails and links to an interactive canvas are not generated files.
func (r *tapResult) read(raw json.RawMessage, video bool, depth int) {
	if depth > 5 || len(raw) == 0 {
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		var direct string
		if depth > 0 && json.Unmarshal(raw, &direct) == nil && cloudURL(direct) {
			r.url = direct
			return
		}
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) == nil && len(items) > 0 {
			r.read(items[0], video, depth+1)
		}
		return
	}
	value := func(keys ...string) string {
		for _, key := range keys {
			var v string
			if json.Unmarshal(fields[key], &v) == nil && v != "" {
				return v
			}
		}
		return ""
	}
	if r.id == "" {
		r.id = value("task_id", "taskId", "job_id", "jobId", "generation_id", "generationId", "request_id", "id")
	}
	if status := value("status", "state"); status != "" {
		r.status = strings.ToLower(status)
	}
	media := "image"
	if video {
		media = "video"
	}
	if r.url == "" {
		r.url = value(media+"_url", media+"Url", "download_url", "downloadUrl", "result_url", "resultUrl")
	}
	for _, k := range []string{media, media + "s", media + "_urls", media + "Urls", "result", "results", "output", "outputs", "data", "task", "media", "assets", "files"} {
		if r.url != "" {
			break
		}
		r.read(fields[k], video, depth+1)
	}
	if r.url == "" {
		r.url = value("url")
	}
}
func parseTap(raw json.RawMessage, video bool) (tapResult, error) {
	var reply struct {
		IsError           bool
		StructuredContent json.RawMessage
		Content           []struct{ Type, Text, URI, MimeType string }
	}
	if json.Unmarshal(raw, &reply) != nil || reply.IsError {
		return tapResult{}, ErrCloud
	}
	var r tapResult
	r.read(reply.StructuredContent, video, 0)
	for _, part := range reply.Content {
		if r.url != "" {
			break
		}
		if part.Type == "text" {
			r.read([]byte(part.Text), video, 0)
		}
		if part.Type == "resource_link" && (video && part.MimeType == "video/mp4" || !video && strings.HasPrefix(part.MimeType, "image/")) {
			r.url = part.URI
		}
	}
	return r, nil
}
func (c Cloud) tapNow(ctx context.Context, s *Step, model, prompt, aspect string, save func(string) error) ([]byte, error) {
	t := c.tap.models[model]
	status := c.tap.status
	args := map[string]string{t.prompt: prompt}
	for k, v := range t.fixed {
		args[k] = v
	}
	if t.aspect != "" {
		if len(t.ratios) > 0 && !slices.Contains(t.ratios, aspect) {
			return nil, ErrCloudTools
		}
		args[t.aspect] = aspect
	} else {
		args[t.prompt] += "\nAspect ratio: " + aspect
	}
	for delay := 3 * time.Second; ; delay = min(delay*2, 20*time.Second) {
		if s.Pending != nil {
			if status.name == "" {
				return nil, ErrCloudTools
			}
			t = status
			args = map[string]string{t.id: s.Pending.ID}
		} else {
			c.stage(StageSubmit)
		}
		raw, err := c.tap.client.Invoke(ctx, t.name, args)
		if err != nil {
			return nil, ErrCloud
		}
		r, err := parseTap(raw, s.Tool == "video")
		if err != nil {
			return nil, err
		}
		switch r.status {
		case "pending", "queued", "generating", "in_progress", "processing", "running":
			r.url = ""
		case "failed", "canceled", "cancelled", "error", "rejected":
			s.Pending = nil
			return nil, ErrCloud
		}
		if s.Pending == nil && idPattern.MatchString(r.id) && status.name != "" {
			if err := save(r.id); err != nil {
				return nil, err
			}
		}
		if r.url != "" {
			c.stage(StageReceive)
			return c.download(ctx, r.url, s.Tool == "video")
		}
		if s.Pending == nil || r.status == "" && r.id == "" || r.status == "completed" || r.status == "success" || r.status == "succeeded" {
			return nil, ErrCloudTools
		}
		c.waiting(r.status)
		if err := waitCloud(ctx, delay); err != nil {
			return nil, err
		}
	}
}

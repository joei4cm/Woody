package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (c Cloud) hfAPI(ctx context.Context, path string, input any, result any) error {
	method := http.MethodGet
	var data []byte
	if input != nil {
		method = http.MethodPost
		data, _ = json.Marshal(input)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.higgsfield.ai/"+path, bytes.NewReader(data))
	if err != nil {
		return ErrCloud
	}
	req.Header.Set("Authorization", "Key "+c.key)
	req.Header.Set("Content-Type", "application/json")
	b, err := c.request(req, 1<<20)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, result) != nil {
		return ErrCloud
	}
	return nil
}
func (c Cloud) upload(ctx context.Context, frame []byte) (string, error) {
	b, err := Frame(frame)
	if err != nil {
		return "", err
	}
	var ticket struct {
		Upload  string            `json:"upload_url"`
		Public  string            `json:"public_url"`
		Headers map[string]string `json:"upload_headers"`
	}
	if err := c.hfAPI(ctx, "files/generate-upload-url", map[string]string{"content_type": "image/png"}, &ticket); err != nil {
		return "", err
	}
	if !cloudURL(ticket.Upload) || !cloudURL(ticket.Public) {
		return "", ErrCloud
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, ticket.Upload, bytes.NewReader(b))
	if err != nil {
		return "", ErrCloud
	}
	req.Header.Set("Content-Type", "image/png")
	for k, v := range ticket.Headers {
		key := strings.ToLower(k)
		if key == "content-type" || strings.HasPrefix(key, "x-amz-") || strings.HasPrefix(key, "x-goog-") {
			req.Header.Set(k, v)
		}
	}
	_, err = c.request(req, 64<<10)
	return ticket.Public, err
}
func waitCloud(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}
func (c Cloud) higgsfield(ctx context.Context, s *Step, model, prompt string, frame, end []byte, aspect string, save func(string) error) ([]byte, error) {
	if s.Pending == nil {
		path := "higgsfield-ai/soul/v2/standard"
		input := map[string]any{"prompt": prompt, "aspect_ratio": aspect}
		if model != Soul {
			path = "bytedance/seedance-2.0/text-to-video"
			input["duration"], input["resolution"] = s.Sampling.ClipSettings()
			input["generate_audio"] = false
			if model == SeedanceFrame {
				path = "bytedance/seedance-2.0/image-to-video"
				delete(input, "aspect_ratio")
				if strings.TrimSpace(prompt) == "" {
					delete(input, "prompt")
				}
				c.stage(StageUpload)
				u, err := c.upload(ctx, frame)
				if err != nil {
					return nil, err
				}
				input["image_url"] = u
				if end != nil {
					last, err := c.upload(ctx, end)
					if err != nil {
						return nil, err
					}
					input["end_image_url"] = last
				}
			}
		}
		var job struct {
			ID string `json:"request_id"`
		}
		c.stage(StageSubmit)
		if err := c.hfAPI(ctx, path, input, &job); err != nil {
			return nil, err
		}
		if err := save(job.ID); err != nil {
			return nil, err
		}
		c.stage(StageWait)
	}
	for delay := 2 * time.Second; ; delay = min(delay*2, 12*time.Second) {
		var result struct {
			ID     string `json:"request_id"`
			Status string
			Images []struct{ URL string }
			Video  struct{ URL string }
		}
		if err := c.hfAPI(ctx, "requests/"+s.Pending.ID+"/status", nil, &result); err != nil {
			return nil, err
		}
		if result.ID != "" && result.ID != s.Pending.ID {
			return nil, ErrCloud
		}
		switch result.Status {
		case "completed":
			c.stage(StageReceive)
			if s.Pending.Video {
				return c.download(ctx, result.Video.URL, true)
			}
			if len(result.Images) == 0 {
				return nil, ErrOutput
			}
			return c.download(ctx, result.Images[0].URL, false)
		case "queued", "in_progress", "pending", "running":
			c.waiting(result.Status)
			if err := waitCloud(ctx, delay); err != nil {
				return nil, err
			}
		case "failed", "nsfw", "canceled", "cancelled":
			s.Pending = nil
			return nil, ErrCloud
		default:
			return nil, ErrCloud
		}
	}
}

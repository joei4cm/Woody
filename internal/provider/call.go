package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"woody/internal/redact"
)

// CallResult is one real completion. Text is the model's answer. Endpoint
// is the fixed phrase when a custom base URL is configured, never the URL.
type CallResult struct {
	Text       string
	Model      string
	Endpoint   string
	DurationMs int64
}

// Complete calls the Anthropic-compatible endpoint once. The token and the
// base URL are read from the environment and are not returned.
//
// configured_key_bool being true is not checked here and would not mean this
// call succeeds. A missing credential is reported as such, without a value.
func Complete(ctx context.Context, model, system, user string) (CallResult, error) {
	token := os.Getenv("ANTHROPIC_AUTH_TOKEN")
	if token == "" {
		token = os.Getenv("ANTHROPIC_API_KEY")
	}
	if token == "" {
		return CallResult{}, fmt.Errorf("no credential found (ANTHROPIC_AUTH_TOKEN or ANTHROPIC_API_KEY is not set)")
	}
	base := strings.TrimRight(os.Getenv("ANTHROPIC_BASE_URL"), "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	endpointNote := "默认端点"
	if os.Getenv("ANTHROPIC_BASE_URL") != "" {
		endpointNote = "自定义端点已配置"
	}
	body, err := json.Marshal(map[string]any{
		"model":      model,
		"max_tokens": 256,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": user}},
	})
	if err != nil {
		return CallResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return CallResult{}, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("authorization", "Bearer "+token)
	req.Header.Set("x-api-key", token)

	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	elapsed := time.Since(start).Milliseconds()
	rd := redact.New([]string{token}, os.Getenv("ANTHROPIC_BASE_URL"))
	if err != nil {
		return CallResult{}, fmt.Errorf("provider call failed: %s", rd.URL(err.Error()))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return CallResult{}, fmt.Errorf("reading provider response: %s", rd.URL(err.Error()))
	}
	if resp.StatusCode >= 300 {
		return CallResult{}, fmt.Errorf("provider returned %d: %s", resp.StatusCode, rd.URL(string(raw)))
	}
	var parsed struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return CallResult{}, fmt.Errorf("provider response was not a message: %s", rd.URL(string(raw)))
	}
	var text strings.Builder
	for _, part := range parsed.Content {
		text.WriteString(part.Text)
	}
	if text.Len() == 0 {
		return CallResult{}, fmt.Errorf("provider returned no text")
	}
	return CallResult{Text: text.String(), Model: model, Endpoint: endpointNote, DurationMs: elapsed}, nil
}

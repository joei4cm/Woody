package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProbeWireBudget(t *testing.T) {
	for _, tt := range []struct{ protocol, path, field string }{
		{Messages, "/v1/messages", "max_tokens"},
		{Responses, "/v1/responses", "max_output_tokens"},
		{Chat, "/v1/chat/completions", "max_tokens"},
		{Gemini, "/v1/models/test:generateContent", "maxOutputTokens"},
		{"ollama", "/api/chat", "num_predict"},
	} {
		t.Run(tt.protocol, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body obj
				if r.Method != "POST" || r.URL.Path != tt.path || json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					return
				}
				if body["tools"] != nil || body["stream"] == true || tt.protocol == Responses && body["store"] != false {
					t.Errorf("unsafe probe %+v", body)
				}
				opts := body
				switch tt.protocol {
				case Gemini:
					opts, _ = body["generationConfig"].(obj)
				case "ollama":
					opts, _ = body["options"].(obj)
				}
				if opts[tt.field] != float64(1024) {
					t.Errorf("missing protocol limit %+v", body)
				}
				if tt.protocol == "ollama" {
					io.WriteString(w, `{"message":{"content":"ok"},"done":true}`)
				} else {
					io.WriteString(w, `{"content":[{"type":"text","text":"ok"}]}`)
				}
			}))
			defer server.Close()
			cfg := ConfiguredAgent{ModelID: "test", Route: Route{Protocol: tt.protocol, Base: server.URL + "/v1", Edit: true}}
			if tt.protocol == "ollama" {
				cfg.ProviderID, cfg.Route.Protocol = "ollama", Chat
				cfg.Route.Window, cfg.Route.Context = 8192, 8192
			}
			call, err := PrepareProbe(cfg, 1024)
			if err != nil {
				t.Fatal(err)
			}
			got, err := call(t.Context(), "guide", "change")
			if err != nil || got.Text != "ok" || calls.Load() != 1 {
				t.Fatalf("%+v %v, calls=%d", got, err, calls.Load())
			}
		})
	}
}

func TestProbeFreezesOriginAndCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body obj
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer original-secret" || json.NewDecoder(r.Body).Decode(&body) != nil || body["max_tokens"] != float64(128) {
			t.Error("resolved account or smaller configured cap changed")
		}
		io.WriteString(w, `{"content":[{"text":"original-secret"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "original-secret")
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	cfg := ConfiguredAgent{ModelID: "test", Route: Route{MaxOutput: 128}}
	call, err := PrepareProbe(cfg, 1024)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "changed-secret")
	t.Setenv("ANTHROPIC_BASE_URL", server.URL+"/changed")
	if _, err := call(t.Context(), "guide", "original-secret"); err == nil {
		t.Fatal("probe forwarded frozen credential in the excerpt")
	}
	got, err := call(t.Context(), "guide", "change")
	if err != nil || got.Text != "[redacted]" {
		t.Fatal("probe failed to freeze and redact original credential", err)
	}
}

func TestProbeRejectsUnsafeRepliesWithoutRetry(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
	}{
		{"redirect", http.StatusTemporaryRedirect, ""},
		{"unavailable", http.StatusServiceUnavailable, ""},
		{"trailing_data", 200, `{"content":[{"text":"ok"}]}` + strings.Repeat(" ", probeResponseBytes)},
		{"over_limit", 200, `{"usage":{"output_tokens":1025},"content":[{"text":"ok"}]}`},
		{"edit", 200, `{"content":[{"text":"ok"},{"type":"tool_use","name":"replace_text","input":{"path":"a","old":"b","new":"c"}}]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tt.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/redirect")
				}
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			}))
			defer server.Close()
			call, err := PrepareProbe(ConfiguredAgent{ModelID: "test", Route: Route{Base: server.URL, Edit: true}}, 1024)
			if err != nil {
				t.Fatal(err)
			}
			got, err := call(t.Context(), "guide", "change")
			if err == nil || got.Text != "" || len(got.Edits) > 0 || calls.Load() != 1 {
				t.Fatalf("%+v %v, calls=%d", got, err, calls.Load())
			}
		})
	}
}

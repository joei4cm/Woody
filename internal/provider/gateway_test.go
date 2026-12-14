package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFourGateways(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "other-provider-secret")
	t.Setenv("TEST_KEY", "my-member-secret")
	for _, tc := range []struct{ protocol, path, header, sse, tool string }{
		{Messages, "/v1/messages", "X-Api-Key", `{"type":"message_start","message":{"usage":{"input_tokens":10}}}
{"type":"content_block_delta","delta":{"text":"first"}}
{"type":"content_block_delta","delta":{"text":" second"}}
{"type":"message_delta","usage":{"output_tokens":4}}
{"type":"message_stop"}`, `{"content":[{"type":"tool_use","name":"replace_text","input":{"path":"a","old":"b","new":"c"}}]}`},
		{Responses, "/v1/responses", "Authorization", `{"type":"response.output_text.delta","delta":"first"}
{"type":"response.output_text.delta","delta":" second"}
{"type":"response.completed","response":{"usage":{"input_tokens":10,"output_tokens":4}}}`, `{"output":[{"type":"function_call","name":"replace_text","arguments":"{\"path\":\"a\",\"old\":\"b\",\"new\":\"c\"}"}]}`},
		{Chat, "/v1/chat/completions", "Authorization", `{"choices":[{"delta":{"content":"first"}}]}
{"choices":[{"delta":{"content":" second"}}]}
{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4}}
[DONE]`, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"replace_text","arguments":"{\"path\":\"a\",\"old\":\"b\",\"new\":\"c\"}"}}]}}]}`},
		{Gemini, "/v1/models/m:streamGenerateContent", "X-Goog-Api-Key", `{"candidates":[{"content":{"parts":[{"text":"first"}]}}]}
{"candidates":[{"content":{"parts":[{"text":" second"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"totalTokenCount":14}}`, `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"replace_text","args":{"path":"a","old":"b","new":"c"}}}]}}]}`},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(r.Header.Get(tc.header), "my-member-secret") || strings.Contains(fmt.Sprint(r.Header), "other-provider-secret") || strings.Contains(string(b), "my-member-secret") {
					t.Error("credential boundary")
				}
				if strings.Contains(string(b), "replace_text") {
					io.WriteString(w, tc.tool)
					return
				}
				if r.URL.Path != tc.path {
					t.Errorf("path %q", r.URL.Path)
				}
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				for _, line := range strings.Split(tc.sse, "\n") {
					fmt.Fprintf(w, "data: %s\n\n", line)
					w.(http.Flusher).Flush()
				}
			}))
			defer srv.Close()
			cfg := ConfiguredAgent{ModelID: "m", Route: Route{Protocol: tc.protocol, Base: srv.URL + "/v1", KeyEnv: "TEST_KEY", InputRate: 1, OutputRate: 2, Edit: true}}
			var seen []string
			res, e := Generate(t.Context(), cfg, "role", "question", false, func(s string) { seen = append(seen, s) })
			if e != nil || len(seen) != 2 || seen[0] != "first" || res.Text != "first second" || res.Usage.Cost != 0.000018 {
				t.Fatalf("%+v %v %q", res, e, seen)
			}
			res, e = Generate(t.Context(), cfg, "role", "question", true, nil)
			if e != nil || len(res.Edits) != 1 || res.Edits[0] != (Edit{"a", "b", "c"}) {
				t.Fatalf("%+v %v", res, e)
			}
		})
	}
}
func TestRouteBoundaries(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "do-not-forward")
	for _, route := range []Route{{Base: "https://other.example/v1"}, {Base: "http://other.example", KeyEnv: "OPENAI_API_KEY"}, {Base: "https://user:pass@other.example", KeyEnv: "MY_KEY"}, {Base: "http://localhost", KeyEnv: "sk-rawkey"}} {
		if (ConfiguredAgent{ModelID: "m", ProviderID: "openai", Route: route}).Ready() == nil {
			t.Fatalf("accepted %+v", route)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected inherited credential")
		}
		switch r.URL.Path {
		case "/redir/chat/completions":
			http.Redirect(w, r, "/leak", 307)
		case "/cut/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"part\"}}]}\n\n")
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	a := ConfiguredAgent{ProviderID: "openai", ModelID: "m", Route: Route{Protocol: Chat, MaxOutput: 3, Context: 6}}
	for _, s := range []string{"/redir", "/cut", "/overflow"} {
		a.Route.Base = srv.URL + s
		q := "hi"
		if s == "/overflow" {
			q = "hello"
		}
		if _, e := Generate(context.Background(), a, "", q, false, func(string) {}); e == nil {
			t.Error(s)
		}
	}
}

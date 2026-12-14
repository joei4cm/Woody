package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"woody/internal/agent"
)

func TestCallIssues(t *testing.T) {
	for _, tc := range []struct {
		status int
		data   string
		want   agent.CallIssue
	}{
		{429, "too many requests", agent.Throttled},
		{429, `{"error":{"code":"insufficient_quota"}}`, agent.Quota},
		{400, `{"error":{"type":"invalid_request_error","message":"Your credit balance is too low"}}`, agent.Quota},
		{402, "", agent.Quota}, {503, "", agent.Unavailable}, {504, "", agent.Timeout},
		{401, "rate limit", ""}, {403, "denied", ""}, {400, "invalid request", ""},
		{200, `{"type":"response.failed","response":{"error":{"code":"rate_limit_exceeded","message":"PRIVATE"}}}`, agent.Throttled},
		{200, `{"error":{"type":"authentication_error"}}`, ""},
		{200, `{"content":[]}`, agent.Unavailable},
		{200, `{"choices":[{"finish_reason":"content_filter"}]}`, ""},
		{200, `{"candidates":[{"finishReason":"SAFETY"}]}`, ""},
		{200, `{"stop_reason":"max_tokens"}`, ""},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.data)
		}))
		cfg := ConfiguredAgent{ID: "test", ModelID: "test", Route: Route{Base: server.URL, Protocol: Messages}}
		_, err := Generate(context.Background(), cfg, "system", "ask", false, nil)
		server.Close()
		if err == nil || agent.Issue(err) != tc.want || strings.Contains(err.Error(), "PRIVATE") {
			t.Errorf("status %d %s: %v %s", tc.status, tc.data, err, agent.Issue(err))
		}
	}
}

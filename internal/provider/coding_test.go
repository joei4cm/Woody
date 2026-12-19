package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkspaceTools(t *testing.T) {
	for _, tc := range []struct{ proto, body string }{
		{Messages, `{"content":[{"type":"tool_use","name":"read_file","input":{"path":"a","line":1}}]}`},
		{Responses, `{"output":[{"type":"function_call","name":"read_file","arguments":"{\"path\":\"a\",\"line\":1}"}]}`},
		{Chat, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"read_file","arguments":"{\"path\":\"a\",\"line\":1}"}}]}}]}`},
		{Gemini, `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"read_file","args":{"path":"a","line":1}}}]}}]}`},
	} {
		t.Run(tc.proto, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(body), "read_file") {
					t.Error("no read tool")
				}
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			res, e := GenerateCoding(context.Background(), ConfiguredAgent{ModelID: "m", Route: Route{Base: srv.URL, Protocol: tc.proto, Edit: true}}, "system", "user")
			if e != nil || len(res.Actions) != 1 || res.Actions[0].Line != 1 {
				t.Fatal(res, e)
			}
			if _, _, e := decode([]byte(tc.body), &CallResult{}); e == nil {
				t.Fatal("workspace call accepted without grant")
			}
		})
	}
}

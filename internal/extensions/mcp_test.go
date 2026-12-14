package extensions

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamableHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     int
			Method string
			Params struct {
				Cursor, Name string
				Arguments    map[string]int
			}
		}
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("unexpected request")
			return
		}
		if req.Method != "initialize" && (r.Header.Get("Mcp-Session-Id") != "session" || r.Header.Get("MCP-Protocol-Version") != "2025-03-26") {
			t.Error("missing negotiated session")
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session")
			io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26","capabilities":{"tools":{}}}}`)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			if req.ID == 2 {
				io.WriteString(w, `{"jsonrpc":"2.0","id":2,"result":{"tools":[],"nextCursor":"more"}}`)
				return
			}
			if req.Params.Cursor != "more" {
				t.Error("missing cursor")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, "event: message\ndata:", `{"jsonrpc":"2.0","id":3,"result":{"tools":[{"name":"read","inputSchema":{"type":"object"}}]}}`)
		case "tools/call":
			if req.Params.Name != "read" || req.Params.Arguments["limit"] != 7 {
				t.Error("unexpected arguments")
			}
			io.WriteString(w, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"output sk-123456789"}]}}`)
		default:
			t.Error("unexpected method")
		}
	}))
	defer srv.Close()
	s := Server{URL: srv.URL}
	tools, e := s.Tools(t.Context(), "")
	if e != nil || len(tools) != 1 || tools[0].Name != "read" {
		t.Fatalf("%v %v", tools, e)
	}
	result, e := s.Call(t.Context(), "", "read", `{"limit":7}`)
	if e != nil || result != "output [redacted]" {
		t.Fatalf("%q %v", result, e)
	}
}

func TestStdioExplicitLaunch(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TEST_SECRET", "private")
	writeFile(t, filepath.Join(root, "server.sh"), `
set -e
if env | grep -q TEST_SECRET; then exit 1; fi
echo started >> started
read -r init
echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}'
read -r notify
read -r operation
echo '{"jsonrpc":"2.0","method":"notifications/message"}'
echo '{"jsonrpc":"2.0","id":2,"result":{"structuredContent":{"done":true}}}'
`)
	s := Server{Command: "sh", Args: []string{"server.sh"}}
	if _, e := s.Call(t.Context(), root, "read", "[]"); e == nil {
		t.Fatal("accepted array")
	}
	if _, e := os.Stat(filepath.Join(root, "started")); !os.IsNotExist(e) {
		t.Fatal("invalid invocation launched server")
	}
	result, e := s.Call(t.Context(), root, "read", "{}")
	if e != nil || result != `{"done":true}` {
		t.Fatalf("%v %s", e, result)
	}
	if _, e := response([]byte(`{"jsonrpc":"2.0","id":3,"result":{}}`), 2); e == nil {
		t.Error("accepted mismatched id")
	}
	if _, e := response([]byte(`{"jsonrpc":"2.0","id":2,"error":{"code":-1,"message":"private"}}`), 2); e == nil || strings.Contains(e.Error(), "private") {
		t.Error("unsafe RPC error")
	}
}

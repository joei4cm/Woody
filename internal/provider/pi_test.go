package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiProposal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_PI_KEY", "secret-not-in-args")
	script := `#!/bin/sh
set -eu
test "$WOODY_PROVIDER_KEY" = secret-not-in-args
test "$PWD" = "$PI_CODING_AGENT_DIR"
grep -q WOODY_PROVIDER_KEY models.json
if grep -q secret-not-in-args models.json; then exit 1; fi
case "$*" in
*secret-not-in-args*) exit 2;;
*--no-builtin-tools*--extension*) test -f propose.ts; echo '{"type":"tool_execution_end","toolName":"replace_text","result":{"details":{"path":"a","old":"a","new":"b"}}}';;
*--no-tools*) ;;
*) exit 3;;
esac
echo '{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"usage":{"input":12,"output":2}}}'
`
	if err := os.WriteFile(filepath.Join(dir, "pi"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := ConfiguredAgent{ProviderID: "local", ModelID: "model", Route: Route{Engine: "pi", Protocol: Chat, Base: "http://localhost:4000/v1", KeyEnv: "TEST_PI_KEY", Edit: true}}
	for i := 0; i <= 1; i++ {
		v, err := Generate(t.Context(), cfg, "system", "user", i == 1, nil)
		if err != nil || v.Text != "done" || len(v.Edits) != i || v.Usage.Used != 14 {
			t.Fatal(v, err)
		}
	}
	if _, err := piEvents(strings.NewReader(`{"type":"tool_execution_end","toolName":"bash"}`), true, nil); err == nil {
		t.Fatal("accepted unknown tool")
	}
}
func TestHarnessCapabilities(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"one","context_window":400000,"supported_reasoning_levels":["high",{"effort":"low"},"bogus"]},{"id":"two","capabilities":{"reasoning":false,"tools":false}},{"id":"three"},{"id":"four","supported_parameters":["tools"]}]}`)
	}))
	defer srv.Close()
	_, limits, p, e := DiscoverProfiles(t.Context(), ConfiguredAgent{ProviderID: "local", Route: Route{Protocol: Chat, Base: srv.URL}})
	if e != nil || limits["one"] != 400000 || p["one"].Efforts != "low high" || p["two"].Supports("high") || !p["two"].NoTools || p["four"].Supports("low") || len(p) != 3 {
		t.Fatal(limits, p, e)
	}
}

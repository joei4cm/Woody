package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/agent"
	"woody/internal/extensions/mux"
)

func TestPermissionProtocol(t *testing.T) {
	repo, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.WriteFile(filepath.Join(repo, "a"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	req := &agent.Request{Repo: repo, Allowed: []string{"a", "b"}}
	os.Symlink("a", filepath.Join(repo, "b"))
	for _, tc := range []struct {
		session, kind, path, policy string
		ask, allow                  bool
	}{
		{"s", "edit", "a", "scope", false, true},
		{"s", "read", "a", "scope", false, true},
		{"s", "edit", "a", "deny", false, false},
		{"s", "edit", "a", "", true, true},
		{"other", "edit", "a", "scope", false, false},
		{"s", "execute", "a", "scope", true, false},
		{"s", "edit", "b", "scope", true, false},
		{"s", "edit", "../a", "scope", true, false},
	} {
		raw := fmt.Sprintf(`{"id":42,"method":"session/request_permission","params":{"sessionId":%q,"toolCall":{"toolCallId":"x","kind":%q,"locations":[{"path":%q}],"rawInput":{"path":%q}},"options":[{"kind":"allow_always","optionId":"forever"},{"kind":"allow_once","optionId":"one"}]}}
{"id":1,"result":{}}
`, tc.session, tc.kind, tc.path, tc.path)
		asked := false
		a := ACP{Approval: tc.policy, Ask: func(ctx context.Context, p Permission) bool { asked = true; return tc.policy == "" }}
		var out bytes.Buffer
		client := acpClient{session: "s", in: bufio.NewScanner(strings.NewReader(raw)), out: json.NewEncoder(&out), permission: func(p acpPermission) string { return a.decide(context.Background(), req, p) }}
		if err := client.call("session/prompt", object{}, nil); err != nil || asked != tc.ask || strings.Contains(out.String(), `"optionId":"one"`) != tc.allow || strings.Contains(out.String(), "forever") {
			t.Errorf("%+v ask=%v err=%v %s", tc, asked, err, out.String())
		}
	}
}

func TestHerdrWorkspace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GH_TOKEN", "dummy")
	t.Setenv("GITHUB_TOKEN", "dummy")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(dir, "log")
	t.Setenv("PANE_LOG", log)
	script := `#!/bin/sh
set -eu
test -z "${GH_TOKEN:-}${GITHUB_TOKEN:-}"
echo "$*" >>"$PANE_LOG"
case "$1 $2" in
"workspace create") test "$3" = --cwd; printf '{"result":{"root_pane":{"pane_id":"%s"}}}' "$TEST_PANE";;
"pane run") test "$3" = w4:p2; sh -c "$4";;
"pane close") test "$3" = w4:p2;;
*) exit 2;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "agent's cli")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s ' \"$1\"\ncat\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_PANE", "wrong pane")
	if _, err := mux.RunPane(t.Context(), "herdr", bin, nil, ""); err == nil {
		t.Fatal("bad pane ID")
	}
	t.Setenv("TEST_PANE", "w4:p2")
	prompt := "private input $(exit 3)\nmore"
	arg := "a' ; exit 8; echo '"
	reply, err := mux.RunPane(t.Context(), "herdr", bin, []string{arg}, prompt)
	cmds, _ := os.ReadFile(log)
	if err != nil || string(reply) != arg+" "+prompt || strings.Contains(string(cmds), "private") || strings.Count(string(cmds), "pane close") != 1 || strings.Count(string(cmds), "pane run") != 1 {
		t.Fatal(err, string(reply), string(cmds))
	}
}

//go:build !windows

package extensions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTapNowTransportIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	t.Setenv("HF_CREDENTIALS", "keep-in-host")
	t.Setenv("NODE_OPTIONS", "private")
	script := `#!/bin/sh
[ "$PWD" = "$HOME" ] && [ -z "$HF_CREDENTIALS" ] && [ -z "$NODE_OPTIONS" ] || exit 1
[ "$2" = "--transport" ] && [ "$3" = "http-only" ] || exit 1
read -r init
echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}'
read -r initialized
read -r operation
case "$operation" in
 *tools/list*) echo '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"generate_image","inputSchema":{"type":"object"}}]}}' ;;
 *tools/call*generate_image*) echo '{"jsonrpc":"2.0","id":2,"result":{"structuredContent":{"task_id":"receipt"}}}' ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "mcp-remote"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, plus := range []bool{false, true} {
		connector, err := TapNowConnector(plus)
		if err != nil {
			t.Fatal(err)
		}
		endpoint := "https://platform.tapnow.ai/mcp"
		if plus {
			endpoint = "https://platform.tapnow.plus/mcp"
		}
		if connector.server.Args[0] != endpoint {
			t.Fatal("wrong account region")
		}
		tools, err := connector.Tools(t.Context())
		if err != nil || len(tools) != 1 || tools[0].Name != "generate_image" {
			t.Fatal(tools, err)
		}
		result, err := connector.Invoke(t.Context(), tools[0].Name, map[string]string{"prompt": "coast"})
		if err != nil || !strings.Contains(string(result), "receipt") {
			t.Fatal(string(result), err)
		}
	}
}

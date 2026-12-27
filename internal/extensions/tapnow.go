package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// A separate, host-initiated OAuth transport. An extension manifest cannot
// opt into the browser environment or override the endpoint or executable.
type TapNow struct {
	server Server
	dir    string
	env    []string
}

func TapNowConnector(plus bool) (*TapNow, error) {
	endpoint := "https://platform.tapnow.ai/mcp"
	if plus {
		endpoint = "https://platform.tapnow.plus/mcp"
	}
	bin, err := exec.LookPath("mcp-remote")
	if err != nil || !filepath.IsAbs(bin) {
		return nil, exec.ErrNotFound
	}
	args := []string{endpoint, "--transport", "http-only"}
	if runtime.GOOS == "windows" {
		// Do not pass OAuth data or user input through a command shell.
		script := filepath.Join(filepath.Dir(bin), "node_modules", "mcp-remote", "dist", "proxy.js")
		bin, err = exec.LookPath("node")
		if err != nil || !filepath.IsAbs(bin) {
			return nil, exec.ErrNotFound
		}
		args = append([]string{script}, args...)
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, exec.ErrNotFound
	}
	t := &TapNow{server: Server{Command: bin, Args: args}, dir: home}
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SystemRoot", "TMPDIR", "TEMP", "TMP", "DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "XAUTHORITY", "LANG"} {
		if v := os.Getenv(k); v != "" {
			t.env = append(t.env, k+"="+v)
		}
	}
	return t, nil
}
func (t *TapNow) Tools(ctx context.Context) ([]Tool, error) {
	return t.server.listTools(ctx, t.dir, t.env, 3*time.Minute)
}
func (t *TapNow) Invoke(ctx context.Context, name string, input map[string]string) (json.RawMessage, error) {
	if name == "" || input == nil {
		return nil, errors.New("missing generation tool")
	}
	var result json.RawMessage
	err := t.server.sessionWith(ctx, t.dir, func(send exchange) error {
		payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": name, "arguments": input}})
		var err error
		result, err = send(payload, 2)
		return err
	}, t.env, 15*time.Minute)
	return result, err
}

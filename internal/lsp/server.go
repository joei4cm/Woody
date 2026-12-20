package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"woody/internal/semantic"
)

type Language string

const (
	Python     Language = "Python"
	TypeScript Language = "TS/JS"
	Rust       Language = "Rust"
)

func For(path string) Language {
	switch filepath.Ext(path) {
	case ".py", ".pyi":
		return Python
	case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs":
		return TypeScript
	case ".rs":
		return Rust
	}
	return ""
}

func (l Language) executable() string {
	var key string
	switch l {
	case Python:
		key = "WOODY_LSP_PYTHON"
	case Rust:
		key = "WOODY_LSP_RUST"
	case TypeScript:
		key = "WOODY_LSP_TYPESCRIPT"
	default:
		return ""
	}
	p := os.Getenv(key)
	if !filepath.IsAbs(p) {
		return ""
	}
	return p
}

func (l Language) Configured() bool { return l.executable() != "" }

func languageID(name string) string {
	switch filepath.Ext(name) {
	case ".py", ".pyi":
		return "python"
	case ".rs":
		return "rust"
	case ".jsx":
		return "javascriptreact"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".tsx":
		return "typescriptreact"
	}
	return "typescript"
}

func fileURI(name string) string {
	p := filepath.ToSlash(name)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// Servers differ on percent-encoding and Windows drive letter casing.
// Never clean, resolve or open a URI received from a server.
func uriKey(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "file" || u.Host != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") {
		return ""
	}
	path := u.Path
	if len(path) > 3 && path[2] == ':' && path[3] == '/' {
		path = strings.ToLower(path[:2]) + path[2:]
	}
	return path
}

func snapshot(root string, lang Language, files map[string][]byte) (map[string]string, error) {
	if len(files) > semantic.MaxFiles {
		return nil, invalid
	}
	uris := map[string]string{}
	total := 0
	for name, body := range files {
		total += len(body)
		if total > semantic.MaxBytes || lang == "" || For(name) != lang || !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name || strings.ContainsAny(name, "\\:") || !utf8.Valid(body) {
			return nil, invalid
		}
		path := filepath.Join(root, name)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return nil, e
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		_, e = f.Write(body)
		if closeErr := f.Close(); e != nil || closeErr != nil {
			return nil, invalid
		}
		uris[uriKey(fileURI(path))] = name
	}
	return uris, nil
}

func settings(l Language, root string, files map[string][]byte, name string) (object, error) {
	switch l {
	case TypeScript:
		// Disable automatic dependency acquisition even for JS-only projects.
		config := `{"compilerOptions":{"allowJs":true,"checkJs":true,"noEmit":true,"jsx":"preserve","target":"ESNext","moduleResolution":"node"},"typeAcquisition":{"enable":false}}`
		return object{"disableAutomaticTypingAcquisition": true, "tsserver": object{"useSyntaxServer": "never"}}, os.WriteFile(filepath.Join(root, "tsconfig.json"), []byte(config), 0600)
	case Rust:
		// Use a synthetic project so no Cargo manifests or build scripts are loaded.
		entry := name
		for dir := filepath.Dir(name); ; dir = filepath.Dir(dir) {
			found := false
			for _, base := range []string{"lib.rs", "main.rs"} {
				candidate := filepath.ToSlash(filepath.Join(dir, base))
				if _, ok := files[candidate]; ok {
					entry = candidate
					found = true
					break
				}
			}
			if found || dir == "." {
				break
			}
		}
		crate := object{"is_workspace_member": true, "root_module": filepath.Join(root, entry), "edition": "2021", "deps": []any{}, "cfg": []any{}}
		return object{"linkedProjects": []any{object{"crates": []any{crate}}}, "cargo": object{"buildScripts": object{"enable": false}, "sysroot": nil}, "procMacro": object{"enable": false}, "diagnostics": object{"enable": true}, "checkOnSave": false}, nil
	}
	return object{}, nil
}

func serverEnv(tmp string) []string {
	env := []string{"HOME=" + tmp, "USERPROFILE=" + tmp, "TMPDIR=" + tmp, "TMP=" + tmp, "TEMP=" + tmp, "XDG_CACHE_HOME=" + tmp, "CARGO_NET_OFFLINE=true"}
	for _, key := range []string{"SystemRoot", "WINDIR", "PATHEXT", "LANG"} {
		if v := os.Getenv(key); v != "" {
			env = append(env, key+"="+v)
		}
	}
	paths := slices.DeleteFunc(filepath.SplitList(os.Getenv("PATH")), func(p string) bool { return !filepath.IsAbs(p) })
	return append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)))
}

func (c *client) open(root, name string, data []byte, opts object) error {
	uri := fileURI(root)
	result, e := c.request("initialize", object{
		"processId": os.Getpid(), "rootUri": uri, "workspaceFolders": []any{object{"uri": uri, "name": "snapshot"}},
		"capabilities":          object{"experimental": object{"serverStatusNotification": true}, "general": object{"positionEncodings": []string{"utf-16"}}, "textDocument": object{"publishDiagnostics": object{}, "definition": object{"linkSupport": true}}},
		"initializationOptions": opts,
	})
	if e != nil {
		return e
	}
	var init struct {
		Capabilities struct{ PositionEncoding string }
	}
	if json.Unmarshal(result, &init) != nil || (init.Capabilities.PositionEncoding != "" && init.Capabilities.PositionEncoding != "utf-16") {
		return invalid
	}
	if e = c.send(object{"method": "initialized", "params": object{}}); e != nil {
		return e
	}
	// With rust-analyzer a didOpen during workspace loading can silently
	// lose diagnostics for a single-file crate. Wait for project readiness.
	if For(name) == Rust {
		for {
			m, err := c.next()
			if err != nil {
				return err
			}
			var state struct{ Quiescent bool }
			if m.Method == "experimental/serverStatus" && json.Unmarshal(m.Params, &state) == nil && state.Quiescent {
				break
			}
		}
	}
	doc := object{"uri": c.uri, "version": 1, "languageId": languageID(name), "text": string(data)}
	return c.send(object{"method": "textDocument/didOpen", "params": object{"textDocument": doc}})
}

var Unavailable = errors.New("language server unavailable")

// Query accepts only filtered source snapshots, never a repository path.
// The result contains host-mapped locations, not server messages or paths.
func Query(parent context.Context, files map[string][]byte, name, identifier string, line int) (string, error) {
	data, ok := files[name]
	lang := For(name)
	exe := lang.executable()
	if !ok || exe == "" {
		return "", Unavailable
	}
	var pos position
	if identifier != "" {
		var valid bool
		pos, valid = locate(data, identifier, line)
		if !valid {
			return "Ambiguous or missing identifier on this line. Check the source and choose a unique occurrence.", nil
		}
	}
	tmp, e := os.MkdirTemp("", "woody-lsp-*")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "src")
	uris, e := snapshot(root, lang, files)
	if e != nil {
		return "", e
	}
	opts, e := settings(lang, root, files, name)
	if e != nil {
		return "", e
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	if lang != Rust {
		cmd.Args = append(cmd.Args, "--stdio")
	}
	cmd.Dir = root
	cmd.Env = serverEnv(tmp)
	processGroup(cmd)
	in, e := cmd.StdinPipe()
	if e != nil {
		return "", e
	}
	defer in.Close()
	out, e := cmd.StdoutPipe()
	if e != nil {
		return "", e
	}
	defer out.Close()
	if e = cmd.Start(); e != nil {
		return "", Unavailable
	}
	stop := context.AfterFunc(ctx, func() { out.Close(); in.Close() })
	defer func() {
		stop()
		in.Close()
		cmd.Cancel()
		cmd.Wait()
	}()
	c := client{in: bufio.NewReader(io.LimitReader(out, 16<<20)), out: in, uri: fileURI(filepath.Join(root, name))}
	if e = c.open(root, name, data, opts); e != nil {
		return "", Unavailable
	}
	var answer string
	if identifier == "" {
		answer, e = c.diagnostics(name, data)
	} else {
		answer, e = c.inspect(pos, uris, files)
	}
	if e != nil {
		return "", Unavailable
	}
	return string(lang) + " LSP · partial snapshot · UTF-16, 1-based\n" + answer, nil
}

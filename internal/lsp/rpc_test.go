package lsp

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
	"time"
)

func TestPosition(t *testing.T) {
	src := []byte("title\n🐎中文 rate2; rate()\nrate=rate()")
	p, ok := locate(src, "rate", 2)
	if !ok || p.Line != 1 || p.Character != 12 {
		t.Fatal(p)
	}
	for _, n := range []int{0, 1, 3, 4} {
		if _, ok = locate(src, "rate", n); ok {
			t.Fatal(n)
		}
	}
	if _, ok = locate([]byte("$rate rateExtra Δrate"), "rate", 1); ok {
		t.Fatal("partial match")
	}
}

func TestLocationBoundary(t *testing.T) {
	if uriKey("file:///C:/A%20B") != uriKey("file:///c%3A/A%20B") {
		t.Fatal("drive")
	}
	for _, bad := range []string{"file://server/path", "https://x", "file:///path#other", "file:///path?secret"} {
		if uriKey(bad) != "" {
			t.Fatal(bad)
		}
	}
	result := json.RawMessage(`[
 {"uri":"file:///private","range":{"start":{"line":0,"character":1}}},
 {"uri":"file:///src/a%20b.ts","range":{"start":{"line":0,"character":1}}},
 {"uri":"file:///src/a%20b.ts","range":{"start":{"line":2,"character":0}}},
 {"targetUri":"file:///src/a%20b.ts","targetSelectionRange":{"start":{"line":0,"character":2}}}
 ]`)
	got, e := locations(result, map[string]string{"/src/a b.ts": "a b.ts"}, map[string][]byte{"a b.ts": []byte("🐎x")})
	if e != nil || len(got) != 1 || got[0] != "a b.ts:1:3" {
		t.Fatal(got, e)
	}
}

func TestFrameLimits(t *testing.T) {
	for _, frame := range []string{"Content-Length: -2", "Content-Length: 4194305", "Content-Length: 2\r\nContent-Length: 2", strings.Repeat("x", 8192)} {
		if _, e := readPacket(bufio.NewReader(strings.NewReader(frame + "\r\n\r\n{}"))); e == nil {
			t.Fatal("accepted invalid frame")
		}
	}
}

func TestReadOnlyRPC(t *testing.T) {
	var in, out bytes.Buffer
	for _, payload := range []string{
		`{"id":9,"method":"workspace/applyEdit","params":{"data":"private"}}`,
		`{"method":"textDocument/publishDiagnostics","params":{"uri":"file:///a.py","version":0,"diagnostics":[]}}`,
		`{"method":"textDocument/publishDiagnostics","params":{"uri":"file:///a.py","version":1,"diagnostics":[{"message":"private","severity":1,"range":{"start":{"line":0,"character":0}}}]}}`,
		`{"id":1,"result":null}`,
	} {
		fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	}
	c := client{uri: "file:///a.py", in: bufio.NewReader(&in), out: &out}
	if _, e := c.request("initialize", nil); e != nil {
		t.Fatal(e)
	}
	got, e := c.diagnostics("a.py", []byte("x"))
	if e != nil || !strings.Contains(got, "error a.py:1:1") || strings.Contains(got+out.String(), "private") || !strings.Contains(out.String(), "-32601") {
		t.Fatal(got, out.String(), e)
	}
}

func TestSnapshotLimits(t *testing.T) {
	t.Setenv("WOODY_LSP_RUST", "./rust-analyzer")
	if Rust.Configured() {
		t.Fatal("relative executable")
	}
	t.Setenv("WOODY_PRIVATE_KEY", "sentinel")
	if strings.Contains(strings.Join(serverEnv(t.TempDir()), " "), "sentinel") {
		t.Fatal("environment leak")
	}
	for _, p := range []string{"../x.py", "dir/../../x.py", "/x.py", "x.rs", "pyrightconfig.json"} {
		if _, e := snapshot(t.TempDir(), Python, map[string][]byte{p: nil}); e == nil {
			t.Fatal(p)
		}
	}
}

func TestCommandDeadline(t *testing.T) {
	if os.PathSeparator != '/' {
		t.Skip("POSIX fixture")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "blocked server")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WOODY_LSP_PYTHON", exe)
	t.Setenv("TMPDIR", dir)
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, e := Query(ctx, map[string][]byte{"a.py": []byte("def f(): pass")}, "a.py", "f", 1)
	entries, err := os.ReadDir(dir)
	if e == nil || ctx.Err() == nil || err != nil || len(entries) != 1 || time.Since(start) > 3*time.Second {
		t.Fatal(e, err, entries)
	}
}

func TestRustReadinessAndReferences(t *testing.T) {
	var in, out bytes.Buffer
	for _, payload := range []string{
		`{"id":1,"result":{"capabilities":{}}}`,
		`{"method":"experimental/serverStatus","params":{"quiescent":false}}`,
		`{"id":10,"method":"workspace/configuration","params":{"items":[{}]}}`,
		`{"method":"experimental/serverStatus","params":{"quiescent":true}}`,
		`{"id":2,"result":{"uri":"file:///lib.rs","range":{"start":{"line":0,"character":3}}}}`,
		`{"id":3,"result":[{"uri":"file:///lib.rs","range":{"start":{"line":0,"character":3}}},{"uri":"file:///main.rs","range":{"start":{"line":0,"character":0}}}]}`,
	} {
		fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	}
	c := client{uri: "file:///main.rs", in: bufio.NewReader(&in), out: &out}
	files := map[string][]byte{"lib.rs": []byte("fn f() {}"), "main.rs": []byte("f()")}
	if e := c.open(t.TempDir(), "main.rs", files["main.rs"], object{}); e != nil {
		t.Fatal(e)
	}
	got, e := c.inspect(position{}, map[string]string{"/lib.rs": "lib.rs", "/main.rs": "main.rs"}, files)
	if e != nil || got != "def lib.rs:1:4\nref main.rs:1:1\n" {
		t.Fatal(got, e)
	}
	transcript := out.String()
	config := strings.Index(transcript, `"id":10`)
	if config < 0 || config > strings.Index(transcript, "textDocument/didOpen") || !strings.Contains(transcript, `"includeDeclaration":true`) {
		t.Fatal(transcript)
	}
}

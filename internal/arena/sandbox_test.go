package arena

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"woody/internal/agent"
)

func TestSandboxBoundary(t *testing.T) {
	for _, remote := range []string{"ssh://home", "tcp://127.0.0.1:2375", "https://localhost/", "npipe:////other/pipe/docker", "unix://other/path", "unix:////other/path"} {
		if localEndpoint(remote) {
			t.Fatal(remote)
		}
	}
	if runtime.GOOS == "windows" && !localEndpoint("npipe:////./pipe/docker_engine") || runtime.GOOS != "windows" && !localEndpoint("unix:///var/run/docker.sock") {
		t.Fatal("local endpoint rejected")
	}
	for _, name := range []string{"--format", "--host=other", "/etc/passwd", "golang:1.27\n--foo"} {
		if _, err := InspectImage(t.Context(), name); err == nil {
			t.Fatal(name)
		}
	}
	for _, bad := range []string{"", "/abs", "go/../go.mod", "a\\b", "a/.GIT/hooks/run", "file:stream", "bad\x00path", "foo/", "."} {
		if _, err := snapshotTar(map[string][]byte{bad: {1}}); err == nil {
			t.Fatal(bad)
		}
	}
	r, err := snapshotTar(map[string][]byte{"cmd/main.go": []byte("text"), "README": []byte("doc")})
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(r)
	for _, name := range []string{"README", "cmd/main.go"} {
		h, e := tr.Next()
		if e != nil || h.Name != name || h.Typeflag != tar.TypeReg || h.Mode != 0600 || h.Linkname != "" {
			t.Fatalf("%+v %v", h, e)
		}
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		t.Fatal("unexpected archive payload")
	}
	flags := sandboxArgs("woody-test", "sha256:"+strings.Repeat("1", 64), "module", []string{"go", "test", "."})
	for _, flag := range []string{"--pull=never", "--rm", "--read-only", "--network=none", "--security-opt=no-new-privileges", "--user=65534:65534", "--cap-drop=ALL", "--pids-limit=96", "--memory=1536m", "--cpus=2", "--log-driver=none", "--ulimit=nproc=96:96", "--ulimit=cpu=70:70", "--entrypoint=/bin/sh", "GOPROXY=off"} {
		if !slices.Contains(flags, flag) {
			t.Fatal("missing", flag)
		}
	}
	for _, flag := range flags {
		if strings.HasPrefix(flag, "--mount") || strings.HasPrefix(flag, "--volume") || flag == "-v" || flag == "--privileged" {
			t.Fatal(flag)
		}
	}
}
func TestSandboxVerification(t *testing.T) {
	for _, command := range []string{"go test ./...", "go test", "go test -run ^TestMain$ ./cmd/... -v -count=1", "go test -run=TestA|TestB -short .", "python -m unittest discover", "python3 -m pytest -q", "pytest tests/test_it.py", "node --test ./tests/x.mjs"} {
		if !SupportsVerification(agent.Verification{Command: command}) {
			t.Fatal("rejected", command)
		}
	}
	for _, command := range []string{"go test -exec evil", "go test -o bin", "go test . && echo", "go test ./../pkg", "go test ./... -count=0", "go test -run=-v", "go test -run", "go test; echo", "go test .\n", "pytest -p malicious", "node --test --import module", "node --test ../../script", "unittest", "sh -c echo", "/tmp/go test .", "python -c something"} {
		if SupportsVerification(agent.Verification{Command: command}) {
			t.Fatal("accepted", command)
		}
	}
	if _, kind, dir := verificationArgs(agent.Verification{Directory: "./module/", Command: "go test ./pkg/"}); kind != "go" || dir != "module" {
		t.Fatal("project subdirectory")
	}
	if SupportsVerification(agent.Verification{Skip: true}) || SupportsVerification(agent.Verification{Directory: "../x"}) {
		t.Fatal("unsafe verification")
	}
}

func TestSandboxEvidence(t *testing.T) {
	for _, tc := range []struct {
		kind, out string
		code      int
		want      string
	}{
		{"go", "{\"Action\":\"pass\",\"Package\":\"x\",\"Test\":\"TestX\"}\n{\"Action\":\"pass\",\"Package\":\"x\"}\n", 0, "1/1"},
		{"go", "{\"Action\":\"fail\",\"Package\":\"x\",\"Test\":\"TestX\"}\n", 1, "0/1"},
		{"go", `{"Action":"build-fail"}`, 1, "0/0"},
		{"go", `{"Action":"pass","Package":"x"}`, 0, ""},
		{"go", `{"Action":"skip","Package":"x","Test":"TestSkipped"}`, 0, ""},
		{"go", "0 tests", 0, ""},
		{"pytest", "1 passed in 0.10s\n", 0, "1/1"},
		{"pytest", "==== 1 failed, 2 passed, 1 skipped in 1.32s ====\n", 1, "2/3"},
		{"pytest", "no tests ran in 0.10s", 5, ""},
		{"unittest", "Ran 2 tests in 0.034s\n\nOK (skipped=1)\n", 0, "1/1"},
		{"unittest", "Ran 2 tests in 0.034s\n\nFAILED (failures=1)\n", 1, "1/2"},
		{"node", "# pass 3\n# fail 0\n", 0, "3/3"},
		{"node", "# pass 1\n# fail 2\n", 1, "1/3"},
		{"node", "# pass 0\n# fail 0\n", 0, ""},
		{"node", "# pass 2\n# fail 0\n", 1, ""},
		{"node", "# pass 2\n# fail 0\n", 137, ""},
	} {
		pass, summary, err := summarize(tc.kind, []byte(tc.out), tc.code)
		if summary != tc.want || pass != (tc.want != "" && tc.code == 0) || (err != nil) != (tc.want == "") {
			t.Errorf("%+v: %t %q %v", tc, pass, summary, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := &sandboxOutput{cancel: cancel}
	if _, err := io.Copy(b, strings.NewReader(strings.Repeat("x", 4<<20+1))); err != nil || !b.overflow || ctx.Err() == nil || b.data.Len() > 4<<20 {
		t.Fatal("output limit")
	}
}

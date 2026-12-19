package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectAndVerify(t *testing.T) {
	p := t.TempDir()
	if err := os.Mkdir(filepath.Join(p, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(n, b string) {
		if e := os.WriteFile(filepath.Join(p, n), []byte(b), 0644); e != nil {
			t.Fatal(e)
		}
	}
	write("go.mod", "module example.org/check\n\ngo 1.23\n")
	write("main.go", "package example")
	write("sub/sub_test.go", "package sub\nimport \"testing\"\nfunc TestRegression(t *testing.T){ t.Fatal(\"regression\") }\n")
	write("package.json", "{}")
	write("pnpm-lock.yaml", "")
	opts := ProjectChecks(p)
	if len(opts) != 3 || opts[2] != "pnpm test" {
		t.Fatal(opts)
	}
	for _, cmd := range []string{"", opts[1]} {
		code, out, err := (Verification{Command: cmd}).Verify(t.Context(), p)
		if err != nil || code == 0 || !strings.Contains(out, "regression") {
			t.Fatal(err, out)
		}
	}
	code, out, err := (Verification{Command: "missing-woody-program && go version"}).Verify(t.Context(), p)
	if code == 0 || err != nil || strings.Contains(out, "go version") {
		t.Fatal("executed after failure")
	}
}

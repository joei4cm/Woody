package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	save := func(r report) string {
		p := filepath.Join(t.TempDir(), "report.json")
		b, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(p, b, 0600); e != nil {
			t.Fatal(e)
		}
		return p
	}
	a := score{Task: "window", BaselineFailed: true, PublicPassed: true, HiddenPassed: true, InScope: true, Restored: true, Calls: 3}
	b := score{Task: "uv", Failure: "execution"}
	r := report{Revision: snapshotRev, Mode: "api", Provider: "openai", Model: "A", Passed: 1, Results: []score{a, b}}
	first := save(r)
	r.Mode = "codex"
	r.Model = "B"
	r.Provider = "codex"
	r.Results = []score{b, a}
	var buf bytes.Buffer
	if e := compare(&buf, []string{first, save(r)}); e != nil || !strings.Contains(buf.String(), "fail (execution)") || !strings.Contains(buf.String(), "1/2") || !strings.Contains(buf.String(), "api/openai") {
		t.Fatal(e, buf.String())
	}
	for _, edit := range []func(*report){
		func(r *report) { r.Passed = 2 },
		func(r *report) { r.SandboxImage = "sha256:" + strings.Repeat("a", 64) },
		func(r *report) { r.SandboxImage = "untrusted" },
		func(r *report) { r.Revision = "other" },
		func(r *report) { r.Results = []score{a} },
		func(r *report) { r.Results = []score{b, b}; r.Passed = 0 },
		func(r *report) { r.Model = "x\ny" },
		func(r *report) { r.Model = "scripted"; r.Provider = ""; r.Mode = "replay" },
	} {
		bad := r
		edit(&bad)
		buf.Reset()
		if e := compare(&buf, []string{first, save(bad)}); e == nil || buf.Len() != 0 {
			t.Fatal(bad)
		}
	}
}

package upgrade

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func asset(tag, name string) Asset {
	return Asset{
		Name:   name,
		URL:    Page + "/download/" + tag + "/" + name,
		Size:   3,
		Digest: "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}
}

func TestReleaseSelection(t *testing.T) {
	now := time.Now()
	const current, next = "v0.0.1_1a4b95", "v0.0.1_000001"
	const host, client = "woody-ui-0.0.1-linux-amd64.tar.gz", "bullseye-0.0.1-linux-arm64.tar.gz"
	bad := asset(next, "bullseye-0.0.1-linux-amd64.tar.gz")
	bad.URL = "https://example.org/" + bad.Name
	items := []release{
		{Tag: next, Date: now.Add(time.Hour), Prerelease: true, Assets: []Asset{asset(next, host), bad, asset(next, client)}},
		{Tag: "v3.0.0", Date: now, Draft: true},
		{Tag: "v0.0.0", Date: now.Add(time.Hour)},
		{Tag: current, Date: now},
	}
	for _, tc := range []struct{ app, os, arch, file string }{
		{"woody", "linux", "amd64", host},
		{"bullseye", "linux", "arm64", client},
		{"bullseye", "linux", "amd64", ""},
		{"bullseye", "ios", "arm64", ""},
		{"woody", "android", "arm64", ""},
	} {
		got, err := choose(items, current, tc.app, tc.os, tc.arch, true)
		if err != nil || got.Tag != next || got.Asset.Name != tc.file {
			t.Errorf("%v got %+v, %v", tc, got, err)
		}
	}
	for _, rev := range []string{current, next, "v0.0.1_123456"} {
		if r, err := choose(items, rev, "woody", "linux", "amd64", rev != current); err != nil || r.Tag != "" {
			t.Fatalf("unsafe upgrade from %s: %v", rev, r)
		}
	}
	items = append(items, release{Tag: "v0.0.10", Date: now}, release{Tag: "v0.0.2", Date: now.Add(time.Hour)})
	if r, err := choose(items, current, "woody", "linux", "amd64", false); err != nil || r.Tag != "v0.0.10" {
		t.Fatal("expected highest stable version", r, err)
	}
}

func TestVerifiedDownload(t *testing.T) {
	const tag = "v1.0.0"
	r := Result{Tag: tag, Asset: asset(tag, "bullseye-1.0.0.dmg")}
	for _, name := range []string{"../escape", "..", "/tmp/file", "test%2f", "x?y"} {
		if asset(tag, name).valid(tag) {
			t.Fatal(name)
		}
	}
	dir := t.TempDir()
	for _, contents := range []string{"ab", "abd", "abcd", "abc"} {
		ctx, cancel := context.WithCancel(t.Context())
		if contents == "abc" {
			cancel()
		}
		_, err := r.save(ctx, dir, strings.NewReader(contents))
		cancel()
		if files, _ := os.ReadDir(dir); err == nil || len(files) != 0 {
			t.Fatalf("accepted invalid download or left partial files: %q", contents)
		}
	}
	path, err := r.save(t.Context(), dir, strings.NewReader("abc"))
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "abc" {
		t.Fatal("verified download unavailable", err)
	}
}

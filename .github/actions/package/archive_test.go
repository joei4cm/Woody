//go:build woody_archive

// Built only in a disposable copy of the project's pinned mygo CLI.
// Exercise its device bundler and private API check without an Apple
// identity. This produces an unsigned developer archive, never an IPA.
// The normal mygo build path still handles all signed distributions.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWoodyDeviceBundle(t *testing.T) {
	root, dest := os.Getenv("WOODY_ROOT"), os.Getenv("WOODY_ARCHIVE")
	if !filepath.IsAbs(root) || !filepath.IsAbs(dest) {
		t.Fatal("missing archive paths")
	}
	t.Chdir(root)
	c, err := loadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	tool, err := newIOSToolchain(c, false)
	if err != nil {
		t.Fatal(err)
	}
	exts, err := iosExtensions(c, c)
	if err != nil || len(exts) != 0 {
		t.Fatalf("unexpected app extensions: %v", err)
	}
	tk := con.start("Building Bullseye for iPhone and iPad")
	bundle, err := tool.buildApp(t.Context(), c, c, tk, buildOptions{work: t.TempDir()}, dest, exts)
	if err == nil {
		err = checkPrivateAPIs(filepath.Join(bundle, c.executableName()))
	}
	if err = tk.end(err, "Built device application"); err != nil {
		t.Fatal(err)
	}
}

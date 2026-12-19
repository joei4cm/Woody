package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"woody/internal/companion"
)

func TestBullseyeIdentity(t *testing.T) {
	raw, err := os.ReadFile("../../mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Name, Identifier string }
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != companion.AppName || cfg.Identifier != "dev.woody.companion" {
		t.Fatalf("client name or paired-app identity drifted: %+v", cfg)
	}
}

func TestExistingProfile(t *testing.T) {
	root := t.TempDir()
	if dir := existingProfile(root); dir != "" {
		t.Fatalf("fresh install reused %q", dir)
	}
	for _, name := range []string{"woody-companion", "Woody Companion", "Bullseye"} {
		path := filepath.Join(root, name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if dir := existingProfile(root); dir != path {
			t.Fatalf("selected %q, want %q", dir, path)
		}
	}
}

package baseline

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFootprintKeepsConcurrentBytesOutOfExit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp := NewFootprint(base)
	fp.Observe(base)
	fp.NoteStep()
	if err := os.WriteFile(path, []byte("agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	agent, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(agent)
	if err := os.WriteFile(path, []byte("agent\nuser"), 0o644); err != nil {
		t.Fatal(err)
	}
	user, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(user)
	exit := fp.Exit()
	if got := string(exit.Files["a.txt"].Content); got != "agent" {
		t.Fatalf("exit content %q", got)
	}
	rep, err := Restore(dir, base, &exit)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored || len(rep.ConflictFiles) != 1 || rep.ConflictFiles[0] != "a.txt" {
		t.Fatalf("report %+v", rep)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "agent\nuser" {
		t.Fatalf("restore overwrote the user edit: %q", got)
	}
}

//go:build linux

package baseline

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchCountsTwoWritesAtOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "add.go")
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
	stop := make(chan struct{})
	watched := make(chan bool, 1)
	go func() { watched <- Watch(dir, fp, stop) }()
	time.Sleep(30 * time.Millisecond)
	// The kernel merges two identical unread events into one, so the second
	// write has to land after the watch has read the first.
	for _, body := range []string{"one", "two"} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	close(stop)
	if !<-watched {
		t.Fatal("inotify watch did not start")
	}
	if clashes := fp.Clashes(); len(clashes) != 1 || clashes[0] != "add.go" {
		t.Fatalf("clashes %v", clashes)
	}
	exit := fp.Exit()
	rep, err := RestoreKeeping(dir, base, &exit, fp.Clashes())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored {
		t.Fatalf("report %+v", rep)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "two" {
		t.Fatalf("content %q err %v", body, err)
	}
}

func TestWatchLeavesALaterUserFileAlone(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "LOCAL_NOTES.txt")
	if err := os.WriteFile(filepath.Join(dir, "add.go"), []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp := NewFootprint(base)
	fp.Observe(base)
	fp.NoteStep()
	stop := make(chan struct{})
	watched := make(chan bool, 1)
	go func() { watched <- Watch(dir, fp, stop) }()
	time.Sleep(50 * time.Millisecond)
	// The open step owns this write, which also closes the step. The notes
	// edit comes after it, with no step open, so it stays the user's.
	if err := os.WriteFile(filepath.Join(dir, "add.go"), []byte("agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if err := os.WriteFile(notes, []byte("note user"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	close(stop)
	if !<-watched {
		t.Fatal("inotify watch did not start")
	}
	if clashes := fp.Clashes(); len(clashes) != 0 {
		t.Fatalf("clashes %v", clashes)
	}
	exit := fp.Exit()
	if got := string(exit.Files["LOCAL_NOTES.txt"].Content); got != "note" {
		t.Fatalf("user file entered the footprint: %q", got)
	}
}

package perf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMarksAndFlush(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	MarkStart("repo.open")
	time.Sleep(2 * time.Millisecond)
	MarkEnd("repo.open")
	MarkEnd("never-started")
	got := Snapshot()
	if len(got) != 1 || got[0].Name != "repo.open" || got[0].ElapsedMs < 0 {
		t.Fatalf("%+v", got)
	}
	path := filepath.Join(t.TempDir(), "woody-perf.json")
	if err := Flush(path); err != nil {
		t.Fatal(err)
	}
	// Flush writes the object form, marks under their key.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatal("flushed bytes are not JSON")
	}
	f, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Marks) != 1 || f.Marks[0].Name != "repo.open" || f.ScrollFrames != nil || f.Samples != nil {
		t.Fatalf("%+v", f)
	}
	var decoded struct {
		Marks []Mark `json:"marks"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Marks) != 1 || decoded.Marks[0].Name != "repo.open" {
		t.Fatalf("%+v", decoded)
	}
}

// TestReadLegacyArray accepts the bare array of marks the older runs wrote,
// which woody-measure merges from.
func TestReadLegacyArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "woody-perf.json")
	if err := os.WriteFile(path, []byte("[{\"name\":\"repo.open\",\"elapsed_ms\":8}]"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Marks) != 1 || f.Marks[0].Name != "repo.open" || f.Marks[0].ElapsedMs != 8 {
		t.Fatalf("%+v", f)
	}
}

// TestScrollOffsetMark checks the offset annotation keeps its own name and
// carries how far the list moved, and is not a counted scroll frame.
func TestScrollOffsetMark(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	MarkScrollOffset(time.Now(), -240)
	got := Snapshot()
	if len(got) != 1 || got[0].Name != "perf.scroll_offset" || got[0].Scroll {
		t.Fatalf("%+v", got)
	}
	if got[0].OffsetPx != -240 || got[0].ElapsedMs < 0 {
		t.Fatalf("%+v", got[0])
	}
}

// TestSampleProcess reads the process twice and reports a number for the
// memory and the processor, and says why the GPU has none.
func TestSampleProcess(t *testing.T) {
	s, err := SampleProcess("idle", 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	window, parseErr := time.ParseDuration(s.Window)
	if s.Moment != "idle" || s.RSSMiB <= 0 || parseErr != nil || window < 200*time.Millisecond {
		t.Fatalf("%+v", s)
	}
	if s.GPU != "N/A" || s.GPUReason == "" {
		t.Fatalf("gpu: %+v", s)
	}
}

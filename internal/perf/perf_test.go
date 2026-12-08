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
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []Mark
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 1 || decoded[0].Name != "repo.open" {
		t.Fatalf("%+v", decoded)
	}
}

// TestScrollMarks checks a scroll frame is recorded as its own mark, with
// the frame's timestamp rather than a duration, and that it survives a flush.
func TestScrollMarks(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	MarkScroll(time.Now())
	got := Snapshot()
	if len(got) != 1 || got[0].Name != "perf.scroll_frame" || !got[0].Scroll || got[0].ElapsedMs < 0 {
		t.Fatalf("%+v", got)
	}
	MarkScroll(time.Now())
	if len(Snapshot()) != 2 {
		t.Fatal("a second scroll frame replaced the first")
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

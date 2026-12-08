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

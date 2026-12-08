package baseline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureRoundTrip(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("two\n"), 0o644)

	b, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	eq, report := BaselineEqual(dir, b)
	if !eq {
		t.Fatal(report)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o644)
	exit, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Restore(dir, b, &exit)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Restored {
		t.Fatalf("conflicts %v", rep.ConflictFiles)
	}
	eq, report = BaselineEqual(dir, b)
	if !eq {
		t.Fatal(report)
	}
}

func TestConflictIsLeftInPlace(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("base\n"), 0o644)
	b, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("agent\n"), 0o644)
	exit, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("user\n"), 0o644)
	rep, err := Restore(dir, b, &exit)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored || len(rep.ConflictFiles) != 1 || rep.ConflictFiles[0] != "a.txt" {
		t.Fatalf("report %+v", rep)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if string(data) != "user\n" {
		t.Fatalf("file was overwritten: %q", data)
	}
}

func TestDiffNamesChangedFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	b, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644)
	text, files, err := UnifiedDiff(dir, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != "a.txt" || !strings.Contains(text, "-one") {
		t.Fatalf("files %v text %s", files, text)
	}
}

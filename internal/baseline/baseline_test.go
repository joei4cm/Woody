package baseline

import (
	"os"
	"os/exec"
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

func TestUntrackedFilesAreCapturedAndRestored(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %s", strings.Join(args, " "), out)
		}
	}
	os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("committed\n"), 0o644)
	git("init", "-q")
	git("add", "tracked.txt")
	git("commit", "-q", "-m", "one")
	os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("user notes\n"), 0o644)

	b, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Files["tracked.txt"].Content) != "committed\n" || string(b.Files["untracked.txt"].Content) != "user notes\n" {
		t.Fatalf("baseline is missing tracked or untracked content: %v", b.Files)
	}
	os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("edited\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("edited notes\n"), 0o644)
	exit, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Restore(dir, b, &exit)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Restored {
		t.Fatalf("restore report %+v", rep)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "tracked.txt"))
	if string(data) != "committed\n" {
		t.Fatalf("tracked file not restored: %q", data)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "untracked.txt"))
	if string(data) != "user notes\n" {
		t.Fatalf("untracked file not restored: %q", data)
	}
}

func TestRestoreKeepsPathsOutsideTaskFootprint(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "task.txt"), []byte("base\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("mine\n"), 0o644)
	b, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The task leaves everything as it was: exit equals the baseline.
	exit, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("mine, edited mid-task\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("new user file\n"), 0o644)

	rep, err := Restore(dir, b, &exit)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.ConflictFiles) != 0 {
		t.Fatalf("conflicts %v", rep.ConflictFiles)
	}
	if len(rep.PreservedFiles) != 2 {
		t.Fatalf("preserved %v", rep.PreservedFiles)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "mine.txt"))
	if string(data) != "mine, edited mid-task\n" {
		t.Fatalf("user edit was overwritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.txt")); err != nil {
		t.Fatalf("user file was removed: %v", err)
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

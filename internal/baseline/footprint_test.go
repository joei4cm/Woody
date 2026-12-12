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

func TestFootprintSecondWriteBeforeStepIsAClash(t *testing.T) {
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
	fp.RecordDiskWrite("add.go", []byte("w"))
	fp.RecordDiskWrite("add.go", []byte("w"))
	if err := os.WriteFile(path, []byte("agent twice"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	got := fp.Clashes()
	if len(got) != 1 || got[0] != "add.go" {
		t.Fatalf("clashes %v", got)
	}
	exit := fp.Exit()
	rep, err := RestoreKeeping(dir, base, &exit, got)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored || len(rep.ConflictFiles) != 1 {
		t.Fatalf("report %+v", rep)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "agent twice" {
		t.Fatalf("content %q err %v", body, err)
	}
}

func TestFootprintChildTraceOwnsEveryWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "add.go")
	other := filepath.Join(dir, "add_test.go")
	if err := os.WriteFile(path, []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp := NewFootprint(base)
	fp.SetChildTracing(true)
	fp.Observe(base)
	fp.NoteStep()
	for i := 0; i < 2; i++ {
		fp.RecordDiskWrite("add.go", []byte("w"))
		fp.NoteAgentWrite("add.go")
	}
	if err := os.WriteFile(path, []byte("agent twice"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	fp.NoteStep()
	fp.RecordDiskWrite("add_test.go", []byte("w"))
	fp.NoteAgentWrite("add_test.go")
	if err := os.WriteFile(other, []byte("test agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err = CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	fp.Reconcile()
	if clashes := fp.Clashes(); len(clashes) != 0 {
		t.Fatalf("clashes %v", clashes)
	}
	exit := fp.Exit()
	rep, err := RestoreKeeping(dir, base, &exit, fp.Clashes())
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Restored {
		t.Fatalf("report %+v", rep)
	}
	for _, name := range []string{"add.go", "add_test.go"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != string(base.Files[name].Content) {
			t.Fatalf("%s left as %q", name, body)
		}
	}
}

func TestFootprintChildTraceLosesToAnOutsideWrite(t *testing.T) {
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
	fp.SetChildTracing(true)
	fp.Observe(base)
	fp.NoteStep()
	fp.RecordDiskWrite("add.go", []byte("w"))
	fp.NoteAgentWrite("add.go")
	fp.RecordDiskWrite("add.go", []byte("w"))
	if err := os.WriteFile(path, []byte("agent then user"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	fp.Reconcile()
	got := fp.Clashes()
	if len(got) != 1 || got[0] != "add.go" {
		t.Fatalf("clashes %v", got)
	}
	exit := fp.Exit()
	rep, err := RestoreKeeping(dir, base, &exit, got)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored {
		t.Fatalf("report %+v", rep)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "agent then user" {
		t.Fatalf("content %q err %v", body, err)
	}
}

func TestFootprintUserFileIsNotAClash(t *testing.T) {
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
	fp.RecordDiskWrite("add.go", []byte("w"))
	fp.RecordDiskWrite("LOCAL_NOTES.txt", []byte("w"))
	if err := os.WriteFile(notes, []byte("note user"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	if clashes := fp.Clashes(); len(clashes) != 0 {
		t.Fatalf("clashes %v", clashes)
	}
}

func TestFootprintCoalescedDiskWritesStayOwned(t *testing.T) {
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
	fp.SetChildTracing(true)
	fp.Observe(base)
	// The child wrote twice but the watch only reported one event.
	fp.RecordDiskWrite("add.go", []byte("agent"))
	fp.NoteAgentWrite("add.go")
	fp.NoteAgentWrite("add.go")
	if err := os.WriteFile(path, []byte("agent twice"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	fp.Reconcile()
	if clashes := fp.Clashes(); len(clashes) != 0 {
		t.Fatalf("clashes %v", clashes)
	}
	exit := fp.Exit()
	if got := string(exit.Files["add.go"].Content); got != "agent twice" {
		t.Fatalf("exit content %q", got)
	}
}

func TestFootprintStagingPathIsIgnored(t *testing.T) {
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
	fp.SetChildTracing(true)
	fp.Observe(base)
	// The child created add.go.new, wrote it, and renamed it onto add.go.
	// The staging path exists in neither the base nor the last sample, so
	// its mismatched counts are nobody's conflict.
	fp.RecordDiskWrite("add.go.new", []byte("staged"))
	fp.RecordDiskWrite("add.go.new", []byte("staged"))
	fp.RecordDiskWrite("add.go", []byte("renamed"))
	fp.NoteAgentWrite("add.go.new")
	fp.NoteAgentWrite("add.go.new")
	fp.NoteAgentWrite("add.go")
	if err := os.WriteFile(path, []byte("renamed"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	fp.Reconcile()
	got := fp.Clashes()
	if len(got) != 0 {
		t.Fatalf("clashes %v", got)
	}
	exit := fp.Exit()
	if file, owned := exit.Files["add.go.new"]; owned && string(file.Content) != "base" {
		t.Fatalf("staging path entered the footprint: %q", file.Content)
	}
	rep, err := RestoreKeeping(dir, base, &exit, got)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Restored {
		t.Fatalf("report %+v", rep)
	}
}

func TestFootprintClashBeforeOwnership(t *testing.T) {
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
	fp.RecordDiskWrite("add.go", []byte("w"))
	fp.RecordDiskWrite("add.go", []byte("w"))
	if err := os.WriteFile(path, []byte("before any step"), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, err := CaptureBaseline(dir)
	if err != nil {
		t.Fatal(err)
	}
	fp.Observe(cur)
	exit := fp.Exit()
	if file, owned := exit.Files["add.go"]; owned && string(file.Content) != "base" {
		t.Fatalf("unowned write entered the footprint: %q", file.Content)
	}
	rep, err := RestoreKeeping(dir, base, &exit, fp.Clashes())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Restored || len(rep.ConflictFiles) != 1 {
		t.Fatalf("report %+v", rep)
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "before any step" {
		t.Fatalf("content %q err %v", body, err)
	}
}

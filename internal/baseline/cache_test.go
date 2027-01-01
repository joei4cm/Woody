package baseline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestIgnoredBuildCache(t *testing.T) {
	repo := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) { cmd := exec.Command("git", args...); cmd.Dir = repo; must(cmd.Run()) }
	git("init", "-q")
	must(os.Mkdir(filepath.Join(repo, "dist"), 0755))
	write := func(name, text string) { must(os.WriteFile(filepath.Join(repo, name), []byte(text), 0644)) }
	write(".gitignore", "/dist/\n")
	write("notes.txt", "keep")
	write("dist/bundle", "a")
	a, e := CaptureBaseline(repo)
	must(e)
	write("dist/bundle", "b")
	b, e := CaptureBaseline(repo)
	must(e)
	if a.ID != b.ID || len(a.Files) != 2 || string(b.Files["notes.txt"].Content) != "keep" {
		t.Fatal("cache retained or notes lost")
	}
	git("add", "-f", "dist/bundle")
	c, e := CaptureBaseline(repo)
	must(e)
	if string(c.Files["dist/bundle"].Content) != "b" {
		t.Fatal("tracked cache omitted")
	}
}
func TestPublishedConcurrentWrite(t *testing.T) {
	f := NewFootprint(Baseline{Files: map[string]File{}})
	f.SetChildTracing(true)
	f.Published("file", []byte("agent"), true)
	f.NoteAgentWrite("file")
	f.Observe(Baseline{Files: map[string]File{"file": {Content: []byte("mine")}}})
	f.Reconcile()
	if len(f.Clashes()) != 1 || len(f.Exit().Files) != 0 {
		t.Fatal("claimed concurrent edit")
	}
}

// Compare event sampling with a full, independently hashed checkpoint.
func BenchmarkWorkspaceObservation(b *testing.B) {
	p := b.TempDir()
	body := make([]byte, 32768)
	for i := range 2048 {
		if err := os.WriteFile(filepath.Join(p, strconv.Itoa(i)), body, 0644); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("checkpoint", func(b *testing.B) {
		for b.Loop() {
			if _, err := CaptureBaseline(p); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("unchanged-event", func(b *testing.B) {
		s := NewSampler(p)
		fp := NewFootprint(Baseline{Files: map[string]File{}})
		s.Observe(fp)
		for b.Loop() {
			s.Observe(fp)
		}
	})
}

func TestReviewStepAndWatcherSampling(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "add.go")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("initial")
	base, err := CaptureBaseline(root)
	if err != nil {
		t.Fatal(err)
	}
	fp := NewFootprint(base)
	fp.Observe(base)
	watcher := NewSampler(root)
	drains := 0
	fp.SetFlush(func() {
		drains++
		// Both scans must hold the same lock through event drain and publication.
		if fp.sampleMu.TryLock() {
			fp.sampleMu.Unlock()
			t.Error("sample may be overtaken during event drain")
		}
	})
	fp.OpenStep(root)
	write("agent")
	watcher.Observe(fp)
	if drains != 2 || len(fp.Clashes()) != 0 || string(fp.Exit().Files["add.go"].Content) != "agent" {
		t.Fatal("missing agent sample")
	}
	write("external")
	watcher.Observe(fp)
	if len(fp.Clashes()) != 1 {
		t.Fatal("lost concurrent user edit")
	}
}

// A late step notification must not claim a user edit already seen by the
// watcher. The next restore must leave it untouched even if the agent fails.
func TestReviewLateStepDoesNotClaimExternalEdit(t *testing.T) {
	root := t.TempDir()
	base, err := CaptureBaseline(root)
	if err != nil {
		t.Fatal(err)
	}
	fp := NewFootprint(base)
	fp.Observe(base)
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("my notes"), 0644); err != nil {
		t.Fatal(err)
	}
	NewSampler(root).Observe(fp)
	fp.OpenStep(root)
	exit := fp.Exit()
	if _, owned := exit.Files["notes.txt"]; owned {
		t.Fatal("late step claimed an external edit")
	}
	if _, err := RestoreKeeping(root, base, &exit, fp.Clashes()); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != "my notes" {
		t.Fatal("lost external edit", err)
	}
}

// A publisher can replace a dirty file atomically while another user edit
// lands before the final scan. Only the exact published version is ours.
func TestPublishedSnapshot(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		root := t.TempDir()
		path := filepath.Join(root, "source")
		write := func(path, content string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
		write(path, "dirty")
		base, err := CaptureBaseline(root)
		if err != nil {
			t.Fatal(err)
		}
		fp := NewFootprint(base)
		fp.SetStepAttribution(false)
		fp.Observe(base)
		stop := make(chan struct{})
		if !Watch(root, fp, stop, func() {
			defer close(stop)
			fp.SetChildTracing(true)
			stage := filepath.Join(root, ".woody-temp")
			write(stage, "approved")
			if err := os.Rename(stage, path); err != nil {
				t.Fatal(err)
			}
			fp.Published("source", []byte("approved"), true)
			fp.NoteAgentWrite("source")
			write(filepath.Join(root, "notes"), "keep")
			if concurrent {
				write(path, "external")
			}
		}) {
			t.Fatal("watch unavailable")
		}
		fp.Reconcile()
		exit := fp.Exit()
		rep, err := RestoreKeeping(root, base, &exit, fp.Clashes())
		if err != nil || rep.Restored == concurrent {
			t.Fatal(err, rep)
		}
		want := "dirty"
		if concurrent {
			want = "external"
		}
		for name, expected := range map[string]string{"source": want, "notes": "keep"} {
			if b, e := os.ReadFile(filepath.Join(root, name)); e != nil || string(b) != expected {
				t.Fatal(name, string(b), e)
			}
		}
	}
}

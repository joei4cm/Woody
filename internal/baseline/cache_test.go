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

package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"woody/internal/agent"
)

func TestACPTracedTask(t *testing.T) {
	if !straceReady() {
		t.Skip("No write tracing")
	}
	var paths []string
	req := agent.Request{Repo: t.TempDir(), TraceWrites: func(p string) { paths = append(paths, p) }}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	out, err := fixtureACP(t, "work").Run(ctx, &req, "hello", nil)
	if err != nil || out != "ab" {
		t.Fatal(out, err)
	}
	if _, err := os.Stat(filepath.Join(req.Repo, "acp-task.txt")); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if filepath.Base(p) == "acp-task.txt" {
			return
		}
	}
	t.Fatal("missing write evidence", paths)
}

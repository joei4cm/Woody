package main

import (
	"context"
	"errors"
	"os"
	"strings"

	"woody/internal/agent"
	"woody/internal/arena"
	"woody/internal/baseline"
)

type imageKey struct{}

func sandboxImage(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(imageKey{}).(string)
	return id, ok
}

// Resolve once, before planning or billing. All workers and all verification
// phases share one immutable local image. No host command on Docker failure.
func sandboxContext(ctx context.Context, image string) (context.Context, error) {
	id, err := arena.InspectImage(ctx, image)
	if err != nil {
		return nil, errors.New("benchmark needs a trusted local Go Docker image (-image)")
	}
	return agent.WithIsolatedVerifier(context.WithValue(ctx, imageKey{}, id), verifyPublic), nil
}

func verifyPublic(ctx context.Context, dir string, v agent.Verification) (int, string, error) {
	id, ok := sandboxImage(ctx)
	if !ok || v.Directory != "" || v.Skip || v.Label() != "go test -count=1 ./..." {
		return 1, "", errors.New("unexpected benchmark verification")
	}
	b, err := baseline.CaptureBaseline(dir)
	if err != nil {
		return 1, "", err
	}
	files := make(map[string][]byte, len(b.Files))
	for name, f := range b.Files {
		if f.IsLink || !os.FileMode(f.Mode).IsRegular() || name != "go.mod" && !strings.HasSuffix(name, ".go") {
			return 1, "", errors.New("unexpected benchmark input")
		}
		files[name] = f.Content
	}
	pass, summary, err := arena.Verify(ctx, id, files, v)
	if err != nil {
		return 1, "", err
	}
	if !pass {
		return 1, summary, nil
	}
	return 0, summary, nil
}

// This fresh archive only contains pinned sources, the allowed edits and a
// single hidden test. A build failure is not evidence of a failing baseline.
func gradeSandbox(ctx context.Context, image string, t task, src map[string]string) (bool, error) {
	files := make(map[string][]byte, len(src)+1)
	for name, data := range src {
		if strings.HasSuffix(name, "_test.go") {
			return false, errors.New("unexpected candidate tests")
		}
		files[name] = []byte(data)
	}
	files[t.dir+"/acceptance_test.go"] = []byte(t.hidden)
	pass, summary, err := arena.Verify(ctx, image, files, agent.Verification{Command: "go test -count=1 -run ^TestAcceptance$ ./..."})
	if err != nil {
		return false, err
	}
	if pass && summary == "1/1" {
		return true, nil
	}
	if !pass && summary == "0/1" {
		return false, nil
	}
	return false, errors.New("missing or ambiguous acceptance result")
}

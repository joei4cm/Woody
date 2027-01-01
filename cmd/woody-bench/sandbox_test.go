package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"woody/internal/agent"
)

func TestVerificationRequiresSandbox(t *testing.T) {
	dir := t.TempDir()
	ctx := agent.WithIsolatedVerifier(t.Context(), verifyPublic)
	fixed := agent.Verification{Command: "go test -count=1 ./..."}
	if code, _, err := fixed.Verify(ctx, dir); err == nil || code == 0 {
		t.Fatal("missing image did not stop execution")
	}
	ctx = context.WithValue(ctx, imageKey{}, "invalid")
	if code, _, err := (agent.Verification{Command: "go version"}).Verify(ctx, dir); err == nil || code == 0 {
		t.Fatal("unexpected host command admitted")
	}
	if err := os.WriteFile(filepath.Join(dir, "private.txt"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixed.Verify(ctx, dir); err == nil || err.Error() != "unexpected benchmark input" {
		t.Fatal(err)
	}
	if pass, err := gradeSandbox(ctx, "invalid", task{}, map[string]string{"override_test.go": "extra"}); pass || err == nil || err.Error() != "unexpected candidate tests" {
		t.Fatal("extra tests", err)
	}
	if _, e := sandboxContext(t.Context(), "invalid image"); e == nil {
		t.Fatal("invalid image accepted")
	}
}

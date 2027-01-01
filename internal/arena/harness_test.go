package arena

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestDriverOneGrant(t *testing.T) {
	d := Driver{ID: "codex", Digest: "sha256:" + strings.Repeat("a", 64)}
	if !d.Supports("openai/model-v1.2") {
		t.Fatal("model rejected")
	}
	for _, bad := range []string{"--config", "", "../model", "bad\nname", "odd;name"} {
		if d.Supports(bad) {
			t.Fatal(bad)
		}
	}
	if (Driver{"extern", d.Digest}).Supports("model") {
		t.Fatal("unknown driver")
	}
	args := driverArgs("woody-driver-test", d.Digest)
	for _, arg := range []string{"--network=none", "--pull=never", "--read-only", "--cap-drop=ALL", "--user=65534:65534", "--security-opt=no-new-privileges", "--log-driver=none", "--no-healthcheck", "--rm"} {
		if !slices.Contains(args, arg) {
			t.Error("missing", arg)
		}
	}
	for _, arg := range args {
		if arg == "-v" || strings.HasPrefix(arg, "--volume") || strings.HasPrefix(arg, "--mount") {
			t.Fatal("unexpected mount")
		}
	}
	const request = "{\"system\":\"test\",\"prompt\":\"task\"}\n"
	const result = "{\"result\":\"reply\"}\n"
	for _, tc := range []struct {
		input   string
		calls   int
		success bool
	}{
		{request + result, 1, true},
		{strings.Replace(request, "task", "another", 1) + result, 0, false},
		{strings.Replace(request, "test", strings.Repeat("a", 4097), 1) + result, 0, false},
		{strings.Replace(request, "test", strings.Repeat("a", 1<<19), 1) + result, 0, false},
		{strings.Replace(request, `"system":`, `"endpoint":"host","system":`, 1) + result, 0, false},
		{request + request + result, 1, false},
		{request + result + result, 1, false},
		{request, 1, false},
		{request + strings.Replace(result, "reply", "arbitrary", 1), 1, false},
	} {
		var in bytes.Buffer
		calls := 0
		err := d.exchange(t.Context(), "test", "task", func(ctx context.Context, s string) (string, error) {
			calls++
			if s != "test" {
				t.Fatal("wrong system")
			}
			return "reply", nil
		}, &in, strings.NewReader(tc.input))
		if (err == nil) != tc.success || tc.calls != calls {
			t.Errorf("valid=%t calls=%d: %v", tc.success, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := d.exchange(ctx, "test", "task", nil, &bytes.Buffer{}, strings.NewReader(request)); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled grant")
	}
}

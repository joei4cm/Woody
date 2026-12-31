package learning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"woody/internal/provider"
)

func trialAPI(base string) provider.ConfiguredAgent {
	return provider.ConfiguredAgent{ExecKind: "provider", ModelID: "example", Route: provider.Route{Base: base, Protocol: provider.Messages}}
}

func TestTrialIsolatedRepeat(t *testing.T) {
	if Limits("pair") != (Budget{Calls: 2, InputBytes: 60000, OutputTokens: 2048, Seconds: 60}) || Limits("repeat") != (Budget{Calls: 4, InputBytes: 120000, OutputTokens: 4096, Seconds: 120}) || Limits("custom") != (Budget{}) {
		t.Fatal("unexpected host limits")
	}
	const input = "diff fragment"
	var a, b atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			System   string
			Messages []struct{ Role, Content string }
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 1 || body.Messages[0].Role != "user" || body.Messages[0].Content != input {
			t.Error("trial leaked history or changed excerpt")
			return
		}
		var n int32
		switch body.System {
		case "base":
			n = a.Add(1)
		case "candidate":
			n = b.Add(1)
		default:
			t.Error("unexpected instructions")
		}
		fmt.Fprintf(w, `{"content":[{"text":"%s-%d"}]}`, body.System, n)
	}))
	defer srv.Close()
	high := Finding{File: "a.go", Line: 1, Severity: "high", Reason: "first report"}
	novel := Finding{File: "a.go", Line: 3, Severity: "medium"}
	oneOff := Finding{File: "a.go", Line: 2, Severity: "medium"}
	parse := func(s string) ([]Finding, error) {
		switch s {
		case "base-1":
			return []Finding{high, high, oneOff}, nil
		case "candidate-1":
			return []Finding{high, oneOff, novel}, nil
		case "base-2":
			different := oneOff
			different.File = "b.go"
			return []Finding{high, different}, nil
		case "candidate-2":
			different := oneOff
			different.Severity = "high"
			reworded := high
			reworded.Reason = "second report"
			return []Finding{novel, different, reworded}, nil
		}
		return nil, errors.New("unexpected response")
	}
	trial := Trial{ID: "trial", Mode: "repeat", Reader: "reviewer", Files: 2, B: Arm{Skill: "contract", Calls: 12, Findings: []Finding{oneOff}}, Calls: 99, Budget: Budget{Calls: 999}}
	var progress []int
	got, err := Compare(t.Context(), trialAPI(srv.URL), trial, "base", "candidate", input, parse, func(n int) { progress = append(progress, n) })
	if err != nil || got.State != "done" || got.Budget != Limits("repeat") || got.Calls != 4 || got.A.Calls != 2 || got.B.Calls != 2 || a.Load() != 2 || b.Load() != 2 || !slices.Equal(progress, []int{1, 2, 3, 4}) {
		t.Fatalf("trial %+v, progress %v, %v", got, progress, err)
	}
	if got.B.Skill != "contract" || !slices.Equal(got.A.Findings, []Finding{high}) || !slices.Equal(got.B.Findings, []Finding{high, novel}) {
		t.Fatalf("unexpected stable findings %+v", got)
	}
}

func TestTrialRejectBeforeDispatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("trial sent unapproved request") }))
	defer srv.Close()
	cfg := trialAPI(srv.URL)
	if !Supports(cfg) {
		t.Fatal("missing API reader")
	}
	for _, mutate := range []func(*provider.ConfiguredAgent){
		func(c *provider.ConfiguredAgent) { c.Disabled = true },
		func(c *provider.ConfiguredAgent) { c.ExecKind = "cli" },
		func(c *provider.ConfiguredAgent) { c.Transport = "acp" },
		func(c *provider.ConfiguredAgent) { c.Route.Engine = "pi" },
		func(c *provider.ConfiguredAgent) { c.ModelID = "" },
	} {
		bad := cfg
		mutate(&bad)
		if Supports(bad) {
			t.Fatal("accepted invalid reader")
		}
	}
	t.Setenv("TRIAL_SECRET", "private-value")
	for _, tt := range []struct{ mode, system, input string }{
		{"custom", "candidate", "change"},
		{"pair", "base", "change"},
		{"pair", "candidate", strings.Repeat("文", 10000)},
		{"pair", strings.Repeat("z", 30000), "change"},
		{"pair", "candidate", "sk-exampleCredential"},
		{"pair", "candidate", "private-value"},
		{"pair", "candidate", "x\x00y"},
		{"pair", "candidate", "\xff"},
	} {
		got, err := Compare(t.Context(), cfg, Trial{Mode: tt.mode}, "base", tt.system, tt.input, func(string) ([]Finding, error) { return nil, nil }, nil)
		if err == nil || got.State != "failed" || got.Calls != 0 {
			t.Errorf("expected no dispatch %+v", got)
		}
	}
}

func TestTrialDiscardsIncompleteEvidence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"content":[{"text":"answer"}]}`)
	}))
	defer srv.Close()
	n := 0
	malformed := errors.New("invalid evidence")
	got, err := Compare(t.Context(), trialAPI(srv.URL), Trial{Mode: "repeat"}, "base", "candidate", "change", func(string) ([]Finding, error) {
		n++
		if n == 2 {
			return nil, malformed
		}
		return []Finding{{File: "a.go", Line: 1}}, nil
	}, nil)
	if !errors.Is(err, malformed) || got.State != "failed" || got.Calls != 2 || len(got.A.Findings)+len(got.B.Findings) != 0 {
		t.Fatalf("trial %+v, %v", got, err)
	}
}

func TestTrialCancellationWhileReading(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, `{"content":[`)
		w.(http.Flusher).Flush()
		if count.Add(1) == 2 {
			cancel()
		}
		select {
		case <-r.Context().Done():
		case <-ctx.Done():
		}
	}))
	defer srv.Close()
	parse := func(string) ([]Finding, error) { t.Error("parsed partial reply"); return nil, nil }
	got, err := Compare(ctx, trialAPI(srv.URL), Trial{Mode: "repeat"}, "base", "candidate", "change", parse, nil)
	if !errors.Is(err, context.Canceled) || got.State != "cancelled" || got.Calls != 2 {
		t.Fatalf("trial %+v, %v", got, err)
	}
	got, err = Compare(ctx, trialAPI(srv.URL), Trial{Mode: "repeat"}, "base", "candidate", "change", parse, nil)
	if !errors.Is(err, context.Canceled) || got.State != "cancelled" || got.Calls != 0 {
		t.Fatalf("trial %+v, %v", got, err)
	}
}

func TestTrialPreparedWindowAndDeadline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("invalid trial reached server") }))
	defer srv.Close()
	cfg := trialAPI(srv.URL)
	cfg.Route.Context = 64
	cfg.Route.MaxOutput = 32
	prepared, err := Prepare(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Route.Context = 64000
	parse := func(string) ([]Finding, error) { t.Error("unexpected reply"); return nil, nil }
	got, err := prepared.Compare(t.Context(), Trial{Mode: "pair"}, "a", strings.Repeat("b", 32), "x", parse, nil)
	if err == nil || got.Calls != 0 || got.State != "failed" {
		t.Fatalf("window not frozen: %+v, %v", got, err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Minute))
	defer cancel()
	got, err = prepared.Compare(ctx, Trial{Mode: "pair"}, "a", "b", "x", parse, nil)
	if !errors.Is(err, context.DeadlineExceeded) || got.Calls != 0 || got.State != "failed" {
		t.Fatalf("expired trial: %+v, %v", got, err)
	}
}

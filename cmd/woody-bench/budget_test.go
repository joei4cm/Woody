package main

import (
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"woody/internal/provider"
)

func TestTaskSelection(t *testing.T) {
	tasks, e := selectCases("catalog, relay")
	if e != nil || len(tasks) != 2 || tasks[0].id != "relay" || tasks[1].id != "catalog" {
		t.Fatal(tasks, e)
	}
	for _, bad := range []string{"relay,", "relay,relay", "catalog,unknown", "   "} {
		if _, e := selectCases(bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}

type failedTransport struct{ calls atomic.Int32 }

func (f *failedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	r.Body.Close()
	return nil, errors.New("remote failure")
}

func TestBudgetStopsBeforeSend(t *testing.T) {
	for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, e := newMeter(4, 1, rate, 1, nil); e == nil {
			t.Fatal("invalid rate")
		}
	}
	next := &failedTransport{}
	m, e := newMeter(2, 1, 1, 1, next)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			req, e := http.NewRequest("POST", "https://example.invalid/", strings.NewReader("test"))
			if e != nil {
				t.Error(e)
				return
			}
			_, _ = m.RoundTrip(req)
		})
	}
	wg.Wait()
	b := m.snapshot()
	if next.calls.Load() != 2 || b.Calls != 2 || b.ReservedMicroUSD != 2*(512+4+outputLimit) || !b.Blocked {
		t.Fatal(next.calls.Load(), b)
	}
	m, e = newMeter(2, 0.001, 1, 1, next)
	if e != nil || m.reserve(4) || m.snapshot().Calls != 0 {
		t.Fatal("spend cap crossed")
	}
	m, e = newMeter(2, 1, 1, 1, next)
	if e != nil || m.reserve(-1) || m.reserve(1) {
		t.Fatal("unknown body accepted")
	}
}

func TestRejectUntrustedCandidate(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "oversize.go"), make([]byte, (128<<10)+1), 0600); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{".", "../sample.go", "oversize.go"} {
		if _, e := candidateSource(root, name); e == nil {
			t.Fatal("accepted", name)
		}
	}
	if os.Symlink("oversize.go", filepath.Join(root, "link.go")) == nil {
		if _, e := candidateSource(root, "link.go"); e == nil {
			t.Fatal("accepted symlink")
		}
	}
}

func TestComplexEvidence(t *testing.T) {
	r := report{Revision: snapshotRev, Mode: "replay", Model: "scripted", Passed: 1, Results: []score{{Task: "catalog", BaselineFailed: true, PublicPassed: true, HiddenPassed: true, InScope: true, Restored: true, Changed: 3, Stages: 3, Probes: 1}}}
	if e := r.validate(); e != nil {
		t.Fatal(e)
	}
	for _, metric := range []*int{&r.Results[0].Changed, &r.Results[0].Stages, &r.Results[0].Probes} {
		old := *metric
		*metric = 0
		if r.validate() == nil {
			t.Fatal("missing cross-package evidence")
		}
		*metric = old
	}
}

// Exercise the actual provider transport path. If an adapter starts using an
// unmetered HTTP client, the second call will reach the loopback fixture.
func TestProviderUsesBenchmarkReservation(t *testing.T) {
	var received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	transport := http.DefaultTransport
	m, err := newMeter(1, 1, 1, 1, transport)
	if err != nil {
		t.Fatal(err)
	}
	http.DefaultTransport = m
	defer func() { http.DefaultTransport = transport }()
	member := provider.ConfiguredAgent{ID: "test", ModelID: "worker", ProviderID: "openai", Route: provider.Route{Protocol: provider.Chat, Base: server.URL, Edit: true, MaxOutput: outputLimit}}
	for range 2 {
		if _, e := provider.GenerateCoding(t.Context(), member, "work", "task"); e == nil {
			t.Fatal("unexpected success")
		}
	}
	if state := m.snapshot(); received.Load() != 1 || state.Calls != 1 || !state.Blocked || state.ReservedMicroUSD <= 0 {
		t.Fatal(received.Load(), state)
	}
}

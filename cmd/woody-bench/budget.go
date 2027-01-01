package main

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
)

// Resolve the entire selection before a single request. Execute in canonical
// order so the CLI argument order cannot change who spends the last grant.
func selectCases(selection string) ([]task, error) {
	all := cases()
	if selection == "" {
		return all, nil
	}
	want := map[string]bool{}
	for _, id := range strings.Split(selection, ",") {
		id = strings.TrimSpace(id)
		if id == "" || want[id] {
			return nil, errors.New("empty or duplicate task")
		}
		want[id] = true
	}
	var out []task
	for _, t := range all {
		if want[t.id] {
			out = append(out, t)
			delete(want, t.id)
		}
	}
	if len(want) > 0 {
		return nil, errors.New("unknown benchmark task")
	}
	return out, nil
}

// No checkout, including worktrees created by team.Batch, may inherit a
// caller's index, hook directory, object store or external filter config.
func isolateGit() error {
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(strings.ToUpper(key), "GIT_") {
			if err := os.Unsetenv(key); err != nil {
				return err
			}
		}
	}
	if err := os.Setenv("GIT_CONFIG_NOSYSTEM", "1"); err != nil {
		return err
	}
	return os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
}

const outputLimit = 4096

type reservation struct {
	Calls, MaxCalls               int
	ReservedMicroUSD, MaxMicroUSD int
	Blocked                       bool
}

type meter struct {
	mu            sync.Mutex
	totals        reservation
	input, output float64
	transport     http.RoundTripper
}

func newMeter(calls int, usd, input, output float64, transport http.RoundTripper) (*meter, error) {
	if calls < 1 || calls > 64 || !(usd >= 0.000001 && usd <= 5) || !(input > 0 && input <= 1e6 && output > 0 && output <= 1e6) {
		return nil, fmt.Errorf("API requires positive -input-rate and -output-rate, -max-calls 1..64 and -max-usd 0.000001..5")
	}
	return &meter{totals: reservation{MaxCalls: calls, MaxMicroUSD: int(math.Floor(usd * 1e6))}, input: input, output: output, transport: transport}, nil
}

func (m *meter) snapshot() reservation {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.totals
}

// Generated API requests use finite, serialized JSON bodies. Count bytes
// conservatively as input tokens, plus protocol overhead and the full output
// ceiling. Never refund an ambiguous or failed HTTP exchange.
func (m *meter) reserve(size int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := &m.totals
	cost := math.Ceil((float64(size)+512)*m.input + outputLimit*m.output)
	if s.Blocked || size <= 0 || s.Calls >= s.MaxCalls || cost > float64(s.MaxMicroUSD-s.ReservedMicroUSD) {
		s.Blocked = true
		return false
	}
	s.Calls++
	s.ReservedMicroUSD += int(cost)
	return true
}

func (m *meter) RoundTrip(req *http.Request) (*http.Response, error) {
	if !m.reserve(req.ContentLength) {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, errors.New("benchmark budget exhausted")
	}
	return m.transport.RoundTrip(req)
}

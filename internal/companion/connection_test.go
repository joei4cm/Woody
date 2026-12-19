package companion

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"woody/internal/link"
)

func TestNetworkRecovery(t *testing.T) {
	for i := 1; i <= 12; i++ {
		low := min(time.Second<<(i-1), time.Minute)
		if d := retryDelay(i); d < low || d > min(low+low/4, time.Minute) {
			t.Fatal(i, d)
		}
	}
	m, h, other := pairedTask()
	other.expired = true
	otherNext := other.next
	h.formFor().text = "preserve me"
	h.armed = "confirm"
	h.pending = &link.Operation{Kind: "cancel"}
	var reads, writes atomic.Int32
	data, _ := json.Marshal(h.view)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
			w.WriteHeader(500)
			return
		}
		if reads.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	h.client = link.Client{Endpoint: server.URL}
	refreshed := make(chan struct{}, 8)
	m.Refresh = func() { refreshed <- struct{}{} }
	wait := func() {
		t.Helper()
		select {
		case <-refreshed:
		case <-time.After(3 * time.Second):
			t.Fatal("no refresh")
		}
	}
	m.poll(h, "")
	wait()
	if h.problem == "" || h.failures != 1 || h.armed != "" || h.pending != nil || h.next.IsZero() {
		t.Fatal("no offline protection")
	}
	m.poll(h, link.Plan)
	if h.busy {
		t.Fatal("write while offline")
	}
	for range 8 {
		m.networkChanged()
	}
	wait()
	m.mu.Lock()
	if m.networkTimer != nil || m.networkEpoch != 1 || !h.next.IsZero() || otherNext != other.next {
		m.mu.Unlock()
		t.Fatal("unexpected path refresh")
	}
	m.poll(h, "")
	m.mu.Unlock()
	wait()
	if h.failures != 0 || h.problem != "" || h.switchedUntil.IsZero() || h.formFor().text != "preserve me" || m.selected != h || reads.Load() != 2 || writes.Load() != 0 {
		t.Fatal("failed to resume without writes")
	}
}

func TestNetworkHandoffCancelsOldRead(t *testing.T) {
	m, h, _ := pairedTask()
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	h.client = link.Client{Endpoint: server.URL}
	h.armed = "act"
	h.pending = &link.Operation{Kind: "accept"}
	done := make(chan struct{}, 1)
	m.Refresh = func() { done <- struct{}{} }
	m.poll(h, "")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("read never started")
	}
	m.mu.Lock()
	m.networkRefresh()
	m.mu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("read not canceled")
	}
	if h.problem != "" || h.busy || !h.next.IsZero() || h.pending != nil || h.armed != "" || h.view.Project != "Atlas" {
		t.Fatal("stale read or approval retained")
	}
}

func TestSearchOnlyOnDemand(t *testing.T) {
	m, h, _ := pairedTask()
	m.pairing = true
	var calls atomic.Int32
	done := make(chan struct{})
	m.join.search = func(ctx context.Context, _ []link.Client, found func(link.Peer)) bool {
		calls.Add(1)
		<-ctx.Done()
		found(link.Peer{Address: "https://100.80.1.2:47731"})
		close(done)
		return true
	}
	m.networkRefresh()
	if calls.Load() != 0 || m.join.stopSearch != nil || !h.next.IsZero() {
		t.Fatal("path change triggered discovery")
	}
	m.mu.Lock()
	m.discover()
	m.stopSearch()
	m.mu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("discovery did not stop")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if calls.Load() != 1 || len(m.join.results) > 0 {
		t.Fatal("late result")
	}
}

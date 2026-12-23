package link

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"woody/internal/workflow"
)

func TestLiveCanvasWatch(t *testing.T) {
	var lock sync.Mutex
	srv, err := Listen(&lock, func() Snapshot { return Snapshot{} }, func(Command) bool { return false }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
	version := "one"
	granted := true
	entered := make(chan struct{}, 1)
	srv.CanvasSync = func(d *Device, req CanvasSync) (LiveCanvas, error) {
		if !granted {
			return LiveCanvas{}, ErrAccess
		}
		if req.Wait {
			entered <- struct{}{}
		}
		view := LiveCanvas{ID: "live", Version: version}
		if req.Version != version {
			view.Slot = &CanvasSlot{Version: version, Graph: workflow.Canvas{}}
		}
		return view, nil
	}
	srv.InviteFull()
	c, err := Pair(t.Context(), srv.Address, srv.Code, "phone")
	if err != nil {
		t.Fatal(err)
	}
	watch := func(ctx context.Context) <-chan error {
		done := make(chan error, 1)
		req := CanvasSync{ID: "live", Version: version, Wait: true}
		go func() {
			v, err := c.SyncCanvas(ctx, req)
			if err == nil && (v.Version == req.Version || v.Slot == nil) {
				err = errors.New("missed update")
			}
			done <- err
		}()
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("read did not start")
		}
		return done
	}
	wait := func(done <-chan error, want error) {
		select {
		case err := <-done:
			if !errors.Is(err, want) {
				t.Fatalf("watch: %v, want %v", err, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("watch blocked host")
		}
	}
	first := watch(t.Context())
	lock.Lock()
	version = "two"
	srv.CanvasChanged()
	lock.Unlock()
	wait(first, nil)
	// A membership change must not release the previously authorized response.
	second := watch(t.Context())
	lock.Lock()
	granted = false
	srv.CanvasChanged()
	lock.Unlock()
	wait(second, ErrAccess)
	lock.Lock()
	granted = true
	lock.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	third := watch(ctx)
	cancel()
	wait(third, ErrNetwork)
}

package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/computer"
	"woody/internal/provider"
)

type windowStub struct{ actions atomic.Int32 }

func (w *windowStub) Capture(context.Context) (computer.Frame, error) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 12)), nil)
	return computer.Frame{JPEG: b.Bytes(), Width: 16, Height: 12, Stamp: "test", At: time.Now()}, nil
}
func (w *windowStub) Apply(ctx context.Context, _ computer.Frame, a computer.Action) (computer.Frame, error) {
	if a.Kind != "click" || *a.X != 4 || *a.Y != 7 {
		return computer.Frame{}, computer.ErrAction
	}
	w.actions.Add(1)
	return w.Capture(ctx)
}
func TestComputerReviewEachStep(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, `{"kind":"click","x":4,"y":7,"reason":"choose"}`)
	}))
	defer srv.Close()
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.own = []provider.ConfiguredAgent{{ID: "eye", ModelID: "vision", Route: provider.Route{Protocol: provider.Chat, Base: srv.URL}}}
	m.openComputer()
	s := &m.computer
	stub := &windowStub{}
	s.driver, s.member, s.goal = stub, "provider:eye", "choose"
	step := func(phase string) {
		m.mu.Lock()
		m.computerStep(phase, 0)
		m.mu.Unlock()
		waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return s.cancel == nil })
		if s.problem != "" {
			t.Fatal(s.problem)
		}
	}
	step("observe")
	step("act")
	if s.picture == nil || calls.Load() != 0 || stub.actions.Load() != 0 {
		t.Fatal("capture must be local")
	}
	step("plan")
	if s.action.Kind != "click" || calls.Load() != 1 || stub.actions.Load() != 0 {
		t.Fatal(s.action)
	}
	step("act")
	step("act")
	if stub.actions.Load() != 1 || s.steps != 1 || calls.Load() != 1 || s.action.Kind != "" {
		t.Fatal("replayed")
	}
	m.mu.Lock()
	m.computerStep("plan", time.Second)
	m.stopComputer()
	m.mu.Unlock()
	if s.open || s.picture != nil || s.frame.Stamp != "" || s.goal != "" {
		t.Fatal("retained window")
	}
}

func TestComputerManualTarget(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.openComputer()
	s := &m.computer
	s.frame, _ = new(windowStub).Capture(t.Context())
	s.picture, _ = ui.DecodeBitmap(s.frame.JPEG)
	tt := ui.NewTester(m.View, 1120, 685)
	tt.Frame()
	tt.Frame()
	tt.Press(350, 350)
	tt.Frame()
	tt.Release(350, 350)
	tt.Frame()
	if s.action.Kind != "click" || s.action.X == nil || *s.action.X < 6 || *s.action.X > 9 {
		t.Fatal(s.action)
	}
	m.EndComputerUse()
	if s.open || s.picture != nil || s.action.Kind != "" {
		t.Fatal("target not cleared")
	}
}

type guidedDriver struct{ windowStub }

func (w *guidedDriver) Capture(ctx context.Context) (computer.Frame, error) {
	f, err := w.windowStub.Capture(ctx)
	f.Stamp = fmt.Sprint(w.actions.Load())
	return f, err
}
func (w *guidedDriver) Apply(ctx context.Context, f computer.Frame, a computer.Action) (computer.Frame, error) {
	if a.Kind != "click" && a.Kind != "down" {
		return computer.Frame{}, computer.ErrAction
	}
	w.actions.Add(1)
	return w.Capture(ctx)
}
func TestGuidedReviewBoundary(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		action := `{"kind":"type","text":"secret","reason":"needs review"}`
		if n == 1 {
			action = `{"kind":"click","x":4,"y":7,"reason":"select"}`
		}
		if n == 2 {
			action = `{"kind":"down","x":5,"y":8,"reason":"scroll"}`
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, action)
	}))
	defer srv.Close()
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	t.Cleanup(m.CloseSharing)
	m.own = []provider.ConfiguredAgent{{ID: "eye", ModelID: "vision", Route: provider.Route{Protocol: provider.Chat, Base: srv.URL}}}
	m.openComputer()
	s := &m.computer
	stub := &guidedDriver{}
	s.driver, s.member, s.goal = stub, "provider:eye", "view"
	s.frame, _ = stub.Capture(t.Context())
	s.limit = 3
	s.pin(computer.Target{X: 4, Y: 7})
	m.mu.Lock()
	m.guide(0)
	m.mu.Unlock()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return s.cancel == nil })
	if calls.Load() != 3 || stub.actions.Load() != 2 || s.action.Kind != "type" || s.limit != 0 || len(s.pins) != 0 || len(s.trace) != 2 {
		t.Fatal(calls.Load(), stub.actions.Load(), s.problem, s.action)
	}
	s.limit = 6
	s.frame.Stamp = "switched"
	m.mu.Lock()
	m.guide(0)
	m.mu.Unlock()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return s.cancel == nil })
	if s.problem == "" || calls.Load() != 3 {
		t.Fatal("foreign window shared")
	}
}

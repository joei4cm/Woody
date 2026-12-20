package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/core"
)

// BenchmarkEventStream measures one steady frame of the progress event
// stream, and one frame that scrolls it. The list is virtualized, so the
// cost should follow the rows in view rather than the 4,000 rows held.
//
// This is the method in mygo's docs/ui/performance.md: ui.Tester, ten frames
// to warm, then the benchmark loop. Run it with
//
//	go test ./internal/app -run '^$' -bench BenchmarkEventStream -benchmem -count=6 -benchtime=300ms
func BenchmarkEventStream(b *testing.B) {
	m := NewModel(filepath.Join(b.TempDir(), "providers.json"))
	m.SetDemo("stream")
	bench(b, m, func(tt *ui.Tester) { tt.Frame() })
}

// BenchmarkReviewFrame measures a steady frame of the diff review, the
// screen a task spends its time on.
func BenchmarkReviewFrame(b *testing.B) {
	m := NewModel(filepath.Join(b.TempDir(), "providers.json"))
	m.SetDemo("review")
	bench(b, m, func(tt *ui.Tester) { tt.Frame() })
}

// BenchmarkEventScroll measures a frame that scrolls the long event stream.
func BenchmarkEventScroll(b *testing.B) {
	m := NewModel(filepath.Join(b.TempDir(), "providers.json"))
	m.SetDemo("stream")
	bench(b, m, func(tt *ui.Tester) { tt.Wheel(640, 400, 0, -240) })
}

// BenchmarkProviderFilter measures a frame that filters the catalog, which
// holds every cached model, down to one provider.
func BenchmarkProviderFilter(b *testing.B) {
	m := NewModel(filepath.Join(b.TempDir(), "providers.json"))
	m.SetDemo("provider")
	n := 0
	bench(b, m, func(tt *ui.Tester) {
		n++
		if n%2 == 0 {
			m.providerPick = ""
		} else {
			m.providerPick = "anthropic"
		}
		m.refilter()
		tt.Frame()
	})
}

func bench(b *testing.B, m *Model, step func(*ui.Tester)) {
	b.Helper()
	tt := ui.NewTester(m.View, 1280, 800)
	for range 10 {
		step(tt)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		step(tt)
	}
}

// rowBuilds counts how many event rows one frame constructs, and which.
var rowBuilds int
var rowMin, rowMax int

// TestEventStreamCost prints one steady frame's cost in a form a person can
// read. It does not fail on a duration.
func TestEventStreamCost(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("stream")
	tt := ui.NewTester(m.View, 1280, 800)
	for range 10 {
		tt.Frame()
	}
	allocs := testing.AllocsPerRun(100, func() { tt.Frame() })
	fmt.Printf("event stream steady frame allocates %.0f times\n", allocs)
	scroll := testing.AllocsPerRun(100, func() { tt.Wheel(640, 400, 0, -48) })
	fmt.Printf("event stream scroll frame allocates %.0f times\n", scroll)
	fmt.Printf("rows built over the run: %d, index range %d..%d\n", rowBuilds, rowMin, rowMax)
	first, last := m.eventState.Visible()
	fmt.Printf("list visible range %d..%d, at end %v\n", first, last, m.eventState.AtEnd())
	if r, ok := tt.Find("进度事件流（4000 行，只构建可见行）"); ok {
		fmt.Printf("heading bounds: x=%.0f y=%.0f w=%.0f h=%.0f\n", r.X, r.Y, r.W, r.H)
	}
	fmt.Printf("texts in the last frame: %d\n", len(tt.Texts()))
	for i, s := range tt.Texts() {
		if i < 12 || i > len(tt.Texts())-4 {
			fmt.Printf("  [%d] %q\n", i, s)
		}
	}
}

func TestIncrementalStepHistory(t *testing.T) {
	m := workspaceModel(t)
	if e := m.session.DraftTask("test"); e != nil {
		t.Fatal(e)
	}
	if e := m.session.Plan(t.Context()); e != nil {
		t.Fatal(e)
	}
	m.refresh()
	id := m.session.Task().ID
	step := core.Event{Name: "task.step_updated", Data: map[string]any{"task_id": id, "step_id": "custom", "status": "running"}}
	m.events = append(m.events, step)
	m.rebuildSteps()
	n := len(m.stepOrder)
	m.rebuildSteps()
	if n == 0 || m.stepState["custom"].Status != "running" || len(m.stepOrder) != n {
		t.Fatal("lost or duplicated step")
	}
	m.events = append(m.events, core.Event{Name: "task.revised"})
	m.rebuildSteps()
	if _, ok := m.stepState["custom"]; ok {
		t.Fatal("revision kept prior progress")
	}
}

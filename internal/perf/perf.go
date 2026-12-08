// Package perf records named durations.
//
// WOODY_PERF=1 makes a command write woody-perf.json before it returns. The
// file is the JSON form of Snapshot. Go 1.27.4 has no exported exit hook, so
// the write is explicit rather than tied to os.Exit.
package perf

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Mark is one finished measurement.
type Mark struct {
	Name      string `json:"name"`
	ElapsedMs int64  `json:"elapsed_ms"`
}

type clock struct {
	start time.Time
	open  bool
}

var (
	mu      sync.Mutex
	pending = map[string]clock{}
	done    []Mark
)

// MarkStart begins a measurement. A second start for the same name replaces
// the first.
func MarkStart(name string) {
	mu.Lock()
	defer mu.Unlock()
	pending[name] = clock{start: time.Now(), open: true}
}

// MarkEnd finishes the measurement started by MarkStart. A name that was
// not started is ignored. A second end replaces the recorded mark.
func MarkEnd(name string) {
	mu.Lock()
	defer mu.Unlock()
	c, ok := pending[name]
	if !ok || !c.open {
		return
	}
	delete(pending, name)
	elapsed := time.Since(c.start).Milliseconds()
	mark := Mark{Name: name, ElapsedMs: elapsed}
	for i := range done {
		if done[i].Name == name {
			done[i] = mark
			return
		}
	}
	done = append(done, mark)
}

// Snapshot returns the finished marks in the order they first completed.
func Snapshot() []Mark {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Mark, len(done))
	copy(out, done)
	return out
}

// Reset drops every mark. Tests use it so packages that share a process
// do not see each other's clocks.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	pending = map[string]clock{}
	done = nil
}

// Flush writes Snapshot as JSON to path. An empty path is woody-perf.json
// in the working directory. The bytes match json.Marshal of Snapshot.
func Flush(path string) error {
	if path == "" {
		path = "woody-perf.json"
	}
	data, err := json.MarshalIndent(Snapshot(), "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

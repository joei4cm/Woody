// Package perf records named durations.
//
// WOODY_PERF=1 makes a command write woody-perf.json before it returns. The
// file is the JSON form of Snapshot. Go 1.27.4 has no exported exit hook, so
// the write is explicit rather than tied to os.Exit.
package perf

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mark is one finished measurement. ElapsedMs is how long it took, or, for a
// perf.scroll_frame mark, the frame's own timestamp in milliseconds since the
// process started: a scroll frame is an instant, and the contract wants the
// time it happened rather than a duration.
type Mark struct {
	Name      string `json:"name"`
	ElapsedMs int64  `json:"elapsed_ms"`
	// Scroll is true when the mark is a scroll frame (perf.scroll_frame),
	// mapped from the frame clock rather than timed as a duration.
	Scroll bool `json:"scroll,omitempty"`
}

type clock struct {
	start time.Time
	open  bool
}

var (
	mu      sync.Mutex
	pending = map[string]clock{}
	done    []Mark
	// started is when the package was first used, so a scroll frame's mark
	// can carry the frame's timestamp instead of a duration.
	started = time.Now()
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

// scrollMark is the name the measurement contract gives a scroll frame.
const scrollMark = "perf.scroll_frame"

// MarkScroll records one scroll frame. ElapsedMs holds the frame's timestamp
// in milliseconds since the process started, not a duration, and Scroll marks
// it so the record says where the number came from. Each frame keeps its own
// entry, in order.
func MarkScroll(frame time.Time) {
	mu.Lock()
	defer mu.Unlock()
	ms := frame.Sub(started).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	done = append(done, Mark{Name: scrollMark, ElapsedMs: ms, Scroll: true})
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
	started = time.Now()
}

// Sample is the process at one moment: idle, while a task runs, or while a
// diff is on screen. RSS is VmRSS from /proc/<pid>/status. CPU is the change
// in utime and stime from /proc/<pid>/stat across Window, as a share of one
// core. GPU is empty when the machine reports none per process.
type Sample struct {
	Moment    string  `json:"moment"`
	RSSMiB    float64 `json:"rss_mib"`
	CPUPct    float64 `json:"cpu_pct"`
	Window    string  `json:"window"`
	GPU       string  `json:"gpu"`
	GPUReason string  `json:"gpu_reason,omitempty"`
}

// SampleProcess reads the process twice, Window apart, and returns what it
// used in between. GPU stays N/A: this machine exposes no per-process GPU
// memory, so the reason says so rather than a number nobody measured.
func SampleProcess(moment string, window time.Duration) (Sample, error) {
	if window <= 0 {
		return Sample{}, fmt.Errorf("sampling window must be positive")
	}
	pid := os.Getpid()
	started := time.Now()
	_, utime, stime, err := procUsage(pid)
	if err != nil {
		return Sample{}, err
	}
	time.Sleep(window)
	rss2, utime2, stime2, err := procUsage(pid)
	if err != nil {
		return Sample{}, err
	}
	actualWindow := time.Since(started)
	ticks := clockTicks()
	cpu := float64(utime2-utime+stime2-stime) / float64(ticks) / actualWindow.Seconds() * 100
	if cpu < 0 {
		cpu = 0
	}
	return Sample{
		Moment:    moment,
		RSSMiB:    float64(rss2) / 1024,
		CPUPct:    cpu,
		Window:    actualWindow.String(),
		GPU:       "N/A",
		GPUReason: "nothing on this machine reports GPU memory per process",
	}, nil
}

// procUsage reads VmRSS in KiB and the process's utime and stime in clock
// ticks. Both come from procfs, which is where the earlier numbers came from.
func procUsage(pid int) (rssKiB, utime, stime int64, err error) {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0, 0, err
	}
	sc := bufio.NewScanner(strings.NewReader(string(status)))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			rssKiB, err = strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return 0, 0, 0, err
			}
		}
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0, 0, err
	}
	// utime and stime are fields 14 and 15. The command name sits in
	// parentheses and may hold spaces, so the count starts after it.
	rest := string(stat)
	if i := strings.LastIndex(rest, ")"); i >= 0 {
		rest = rest[i+1:]
	}
	fields := strings.Fields(rest)
	if len(fields) < 15 {
		return 0, 0, 0, fmt.Errorf("proc stat has %d fields", len(fields))
	}
	utime, err = strconv.ParseInt(fields[11], 10, 64)
	if err != nil {
		return 0, 0, 0, err
	}
	stime, err = strconv.ParseInt(fields[12], 10, 64)
	if err != nil {
		return 0, 0, 0, err
	}
	return rssKiB, utime, stime, nil
}

// clockTicks is the kernel's clock tick, from the aux vector when it is
// there and 100 otherwise, which is what Linux reports on this machine.
func clockTicks() int64 {
	data, err := os.ReadFile("/proc/self/auxv")
	if err != nil {
		return 100
	}
	for i := 0; i+16 <= len(data); i += 16 {
		var key, val uint64
		for b := 0; b < 8; b++ {
			key |= uint64(data[i+b]) << (8 * b)
			val |= uint64(data[i+8+b]) << (8 * b)
		}
		if key == 17 && val > 0 { // AT_CLKTCK
			return int64(val)
		}
		if key == 0 {
			break
		}
	}
	return 100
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

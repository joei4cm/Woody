// Package perf records named durations.
//
// WOODY_PERF=1 makes a command write woody-perf.json before it returns. The
// file is the JSON form of File. Go 1.27.4 has no exported exit hook, so the
// write is explicit rather than tied to os.Exit.
//
// The counted scroll frames never come from this package: woody-measure maps
// them from the render side's MYGO_FRAME_STATS log, which sees every frame
// the window presents. The view's callbacks cannot do that — they do not run
// on repaint-only frames — so MarkScrollOffset only annotates offsets.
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

// Mark is one finished measurement. ElapsedMs is how long it took. Three
// names carry other things in it:
//
//   - perf.scroll_offset: a frame moved the progress list. ElapsedMs is the
//     frame's time since process start and OffsetPx how far the list moved.
//     An annotation, not a count of scroll frames.
//   - perf.scroll_frame: one frame of the render side's MYGO_FRAME_STATS log
//     inside the wheel window, which woody-measure maps into the file.
//     ElapsedMs is that frame's own duration, Seq its number in the log and
//     WallMs its wall clock (reconstructed from the log's second-resolution
//     prefixes and the durations between them). Scroll is true on exactly
//     these marks.
type Mark struct {
	Name      string  `json:"name"`
	ElapsedMs int64   `json:"elapsed_ms"`
	Scroll    bool    `json:"scroll,omitempty"`
	OffsetPx  float64 `json:"offset_px,omitempty"`
	Seq       int     `json:"seq,omitempty"`
	WallMs    int64   `json:"wall_ms,omitempty"`
}

// Meta names the binary a file describes. Label is the commit the binary was
// built from; Measured is when the pass ran, RFC 3339.
type Meta struct {
	Label    string `json:"label"`
	Measured string `json:"measured"`
}

// Median is one number over several runs of the same pass.
type Median struct {
	Runs   []int64 `json:"runs"`
	Median int64   `json:"median"`
}

// Startup holds the cold-start numbers woody-measure took over Runs of a
// prebuilt binary. WindowInteractive is the in-interface mark: the first
// frame that built the open-repository control, timed from process start.
// WindowShown is the window's ready-to-show callback, kept so the number
// stays comparable with runs of older binaries whose only mark ended there.
type Startup struct {
	Runs                int    `json:"runs"`
	WindowInteractiveMs Median `json:"window_interactive_ms"`
	WindowShownMs       Median `json:"window_shown_ms"`
	RepoOpenMs          Median `json:"repo_open_ms"`
}

// ScrollFrames summarizes the perf.scroll_frame marks woody-measure mapped
// from the render side's frame log: every frame MYGO_FRAME_STATS=all logged
// inside the wheel window. FPS is Frames over WindowS. The source names the
// log, so a reader can tell the frames apart from anything a view callback
// annotated; the offset annotations never enter Frames or these numbers.
type ScrollFrames struct {
	Source   string  `json:"source"`
	Frames   int     `json:"frames"`
	WindowS  float64 `json:"window_s"`
	MedianMs float64 `json:"median_ms"`
	P95Ms    float64 `json:"p95_ms"`
	WorstMs  float64 `json:"worst_ms"`
	FPS      float64 `json:"fps"`
}

// Clicks is the click-to-response timing: how long a press --settle of the
// DM send took, from the click to the frame that shows the plan. The
// automation socket's own round trip is inside the number, and Note says so.
type Clicks struct {
	RunsMs   []int64 `json:"runs_ms"`
	MedianMs int64   `json:"median_ms"`
	Note     string  `json:"note"`
}

// File is the JSON form of woody-perf.json. A command writes Marks on exit;
// woody-measure fills the rest as its passes run, merging into the file the
// binary wrote.
type File struct {
	Meta         *Meta         `json:"meta,omitempty"`
	Marks        []Mark        `json:"marks"`
	Startup      *Startup      `json:"startup,omitempty"`
	ScrollFrames *ScrollFrames `json:"scroll_frames,omitempty"`
	Clicks       *Clicks       `json:"clicks,omitempty"`
	Samples      []Sample      `json:"samples,omitempty"`
}

type clock struct {
	start time.Time
	open  bool
}

var (
	mu      sync.Mutex
	pending = map[string]clock{}
	done    []Mark
	// started is when the package was first used, so an offset mark can
	// carry the frame's time instead of a duration.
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

// scrollOffsetMark names the offset annotation the view writes when a frame
// moved the progress list.
const scrollOffsetMark = "perf.scroll_offset"

// MarkScrollOffset records that a frame moved the progress list by deltaPx.
// ElapsedMs holds the frame's time in milliseconds since the process
// started. The view callbacks only run on frames that rebuild the view, so
// these marks miss repaint-only frames and count nothing; they say where
// the list moved, and woody-measure maps the counted perf.scroll_frame
// records from the render side's frame log.
func MarkScrollOffset(frame time.Time, deltaPx float32) {
	mu.Lock()
	defer mu.Unlock()
	ms := frame.Sub(started).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	done = append(done, Mark{Name: scrollOffsetMark, ElapsedMs: ms, OffsetPx: float64(deltaPx)})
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

// Flush writes the file the command is responsible for: Marks only, leaving
// the passes of woody-measure to fill in the rest of a File. An empty path
// is woody-perf.json in the working directory.
func Flush(path string) error {
	return WriteFile(path, File{Marks: Snapshot()})
}

// WriteFile writes f as JSON to path. An empty path is woody-perf.json in
// the working directory.
func WriteFile(path string, f File) error {
	if path == "" {
		path = "woody-perf.json"
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// Read parses a woody-perf.json. Runs before the file took its object form
// wrote a bare array of marks; Read accepts that form too, so woody-measure
// can merge a file an older binary wrote.
func Read(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err == nil {
		return f, nil
	}
	var marks []Mark
	if err := json.Unmarshal(data, &marks); err != nil {
		return File{}, fmt.Errorf("not a woody-perf.json: %w", err)
	}
	return File{Marks: marks}, nil
}

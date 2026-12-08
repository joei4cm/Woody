// Command woody-measure runs the measurement passes of docs/perf.md against
// a prebuilt woody-ui binary and merges what they saw into a woody-perf.json.
//
//	woody-measure scroll   -bin APP -repo DIR -dir WORK [-label L] [-wheels N]
//	woody-measure startup  -bin APP -repo DIR -dir WORK [-label L] [-runs N]
//
// startup is the cold-start pass: runs of the prebuilt binary, each timed
// from process start to the in-interface mark, the first frame that built
// the open-repository control. The ready-to-show mark (window.shown) rides
// along, one caliber older runs compare with.
// scroll starts the app on the demo stream with MYGO_FRAME_STATS=all and
// MYGO_UNCAPPED=1, sends wheel events through the automation socket, and
// maps every frame the render side logged inside that window into the file
// as perf.scroll_frame marks with a median/p95/worst summary. The offset
// annotations the app itself writes (perf.scroll_offset) only say where the
// list moved: view callbacks do not run on repaint-only frames, so they are
// not a count, and this pass is where the counted frames come from.
//
// The binary needs the automation plugin (built with -tags e2e) and
// mygo-automation on PATH. Each pass runs the binary in a raw directory of
// its own and merges into WORK/woody-perf.json, so passes compose in any
// order. Every number a pass reports is of a prebuilt binary: no pass
// compiles anything.
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"woody/internal/perf"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "scroll":
		var c config
		c.parse(os.Args[2:])
		scroll(c)
	case "startup":
		var c config
		c.parse(os.Args[2:])
		startup(c, c.runs)
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: woody-measure scroll|startup -bin APP -repo DIR -dir WORK [-label L] [-wheels N] [-runs N] [-socket PATH]")
	os.Exit(2)
}

// config is the flags a pass takes.
type config struct {
	bin    string
	repo   string
	dir    string
	label  string
	socket string
	wheels int
	runs   int
}

func (c *config) parse(args []string) {
	c.wheels = 30
	c.runs = 3
	c.socket = "/tmp/woody-measure.sock"
	c.label = "unlabeled"
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-bin", "-repo", "-dir", "-label", "-socket":
			if i+1 >= len(args) {
				fatalf("%s needs a value", args[i])
			}
			v := args[i+1]
			i++
			switch args[i-1] {
			case "-bin":
				c.bin = v
			case "-repo":
				c.repo = v
			case "-dir":
				c.dir = v
			case "-label":
				c.label = v
			case "-socket":
				c.socket = v
			}
		case "-wheels", "-runs":
			if i+1 >= len(args) {
				fatalf("%s needs a number", args[i])
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n <= 0 {
				fatalf("%s needs a positive number", args[i])
			}
			i++
			if args[i-1] == "-wheels" {
				c.wheels = n
			} else {
				c.runs = n
			}
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) > 0 {
		fatalf("unknown arguments %s", strings.Join(rest, " "))
	}
	if c.bin == "" || c.repo == "" || c.dir == "" {
		fatalf("-bin, -repo and -dir are required")
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "woody-measure: "+format+"\n", args...)
	os.Exit(1)
}

// ---- running the app -----------------------------------------------------

// appRun is one running woody-ui process.
type appRun struct {
	cmd     *exec.Cmd
	shown   chan struct{}
	exited  chan error
	onError func()
}

// startApp starts the binary in dir with env added. Its stdout is watched
// for WOODY_UI_SHOWN; its stderr goes to stderrPath, where the render side's
// frame log lands.
func startApp(bin string, args []string, env []string, dir, stderrPath string) (*appRun, error) {
	errf, err := os.Create(stderrPath)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = errf
	out, err := cmd.StdoutPipe()
	if err != nil {
		errf.Close()
		return nil, err
	}
	a := &appRun{
		cmd:     cmd,
		shown:   make(chan struct{}),
		exited:  make(chan error, 1),
		onError: func() { errf.Close() },
	}
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "WOODY_UI_SHOWN") {
				close(a.shown)
				return
			}
		}
	}()
	if err := cmd.Start(); err != nil {
		errf.Close()
		return nil, err
	}
	go func() { a.exited <- cmd.Wait() }()
	return a, nil
}

func (a *appRun) waitShown(timeout time.Duration) error {
	select {
	case <-a.shown:
		return nil
	case err := <-a.exited:
		a.onError()
		return fmt.Errorf("the app exited before it was shown: %v", err)
	case <-time.After(timeout):
		a.onError()
		return fmt.Errorf("the app did not show within %s", timeout)
	}
}

func (a *appRun) waitExit(timeout time.Duration) error {
	select {
	case err := <-a.exited:
		a.onError()
		return err
	case <-time.After(timeout):
		a.onError()
		return fmt.Errorf("the app did not exit within %s", timeout)
	}
}

// ---- the automation client -------------------------------------------------

// auto shells out to mygo-automation. The socket and session travel in the
// environment, so commands stay plain.
type auto struct {
	socket  string
	session string
}

func newAuto(socket string) *auto {
	if _, err := exec.LookPath("mygo-automation"); err != nil {
		fatalf("mygo-automation is not on PATH: install it with\n  go install github.com/egoist/mygo/plugins/automation/cmd/mygo-automation")
	}
	return &auto{socket: socket, session: "woody-measure"}
}

func (a *auto) run(args ...string) string {
	cmd := exec.Command("mygo-automation", args...)
	cmd.Env = append(os.Environ(),
		"MYGO_AUTOMATION="+a.socket,
		"MYGO_AUTOMATION_SESSION="+a.session)
	out, err := cmd.CombinedOutput()
	if err != nil {
		fatalf("mygo-automation %s: %s (%v)", strings.Join(args, " "), out, err)
	}
	return string(out)
}

// ---- the render side's frame log -------------------------------------------

// frameLine is one frame the render side logged.
type frameLine struct {
	sec  time.Time // the log prefix, second resolution
	no   int
	ms   float64
	wall time.Time // reconstructed: see reconstruct
}

var frameRe = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) mygo: frame (\d+) took ([0-9.]+) ms:`)

func parseFrames(path string) ([]frameLine, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []frameLine
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m := frameRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue // rate lines, automation chatter, anything else
		}
		sec, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local)
		if err != nil {
			return nil, fmt.Errorf("frame log prefix %q: %v", m[1], err)
		}
		no, _ := strconv.Atoi(m[2])
		ms, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			return nil, fmt.Errorf("frame duration %q: %v", m[3], err)
		}
		out = append(out, frameLine{sec: sec, no: no, ms: ms})
	}
	return out, sc.Err()
}

// reconstruct gives each frame a wall clock. The log's own prefixes have
// second resolution; inside a second, frames are anchored at its start and
// advanced by their own durations, so an estimate is ever only a frame or
// two from the truth and never crosses into the next logged second.
func reconstruct(frames []frameLine) {
	var t time.Time
	for i := range frames {
		f := &frames[i]
		if t.IsZero() || t.Before(f.sec) {
			t = f.sec // frames resumed after a gap
		}
		if !t.Before(f.sec.Add(time.Second)) {
			t = f.sec // this bucket filled: re-anchor at its start
		}
		f.wall = t
		t = t.Add(time.Duration(f.ms * float64(time.Millisecond)))
	}
}

// ---- merging ----------------------------------------------------------------

// mergeInto runs mutate on the accumulator WORK/woody-perf.json, which the
// passes of woody-measure build up. A missing accumulator starts empty; a
// pass that ran earlier keeps what it put there.
func mergeInto(dir string, mutate func(f *perf.File)) *perf.File {
	path := filepath.Join(dir, "woody-perf.json")
	f, err := perf.Read(path)
	if err != nil {
		if !os.IsNotExist(err) {
			fatalf("read %s: %v", path, err)
		}
		f = perf.File{}
	}
	mutate(&f)
	if err := perf.WriteFile(path, f); err != nil {
		fatalf("write %s: %v", path, err)
	}
	return &f
}

// ---- the startup pass --------------------------------------------------------

// startup is the cold-start pass: runs of the prebuilt binary, each timed
// from process start to the in-interface mark — the first frame that built
// the open-repository control, which is when it can take input.
func startup(c config, runs int) {
	interactive := make([]int64, 0, runs)
	shown := make([]int64, 0, runs)
	open := make([]int64, 0, runs)
	for i := 0; i < runs; i++ {
		raw := filepath.Join(c.dir, fmt.Sprintf("raw-startup-%d", i))
		if err := os.MkdirAll(raw, 0o755); err != nil {
			fatalf("%v", err)
		}
		a, err := startApp(c.bin,
			[]string{"--repo", c.repo, "--exit-after", "3s"},
			[]string{"WOODY_PERF=1"},
			raw, filepath.Join(raw, "stderr.log"))
		if err != nil {
			fatalf("start %s: %v", c.bin, err)
		}
		if err := a.waitShown(12 * time.Second); err != nil {
			fatalf("%v", err)
		}
		if err := a.waitExit(30 * time.Second); err != nil {
			fatalf("%v", err)
		}
		f, err := perf.Read(filepath.Join(raw, "woody-perf.json"))
		if err != nil {
			fatalf("read run %d's marks: %v", i, err)
		}
		interactive = append(interactive, markOf(f, "window.interactive", i))
		shown = append(shown, markOf(f, "window.shown", i))
		open = append(open, markOf(f, "repo.open", i))
	}
	mergeInto(c.dir, func(f *perf.File) {
		f.Meta = &perf.Meta{Label: c.label, Measured: time.Now().Format(time.RFC3339)}
		f.Startup = &perf.Startup{
			Runs:                runs,
			WindowInteractiveMs: medianOf(interactive),
			WindowShownMs:       medianOf(shown),
			RepoOpenMs:          medianOf(open),
		}
	})
	fmt.Printf("startup over %d runs: window.interactive median %d ms %v, window.shown median %d ms %v, repo.open median %d ms %v\n",
		runs, medianOf(interactive).Median, interactive,
		medianOf(shown).Median, shown, medianOf(open).Median, open)
}

// markOf digs one mark out of a run's file; a pass without it is a broken
// run, not a zero.
func markOf(f perf.File, name string, run int) int64 {
	for _, m := range f.Marks {
		if m.Name == name {
			return m.ElapsedMs
		}
	}
	fatalf("run %d recorded no %s mark", run, name)
	return 0
}

func medianOf(v []int64) perf.Median {
	s := append([]int64(nil), v...)
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	med := s[len(s)/2]
	if len(s)%2 == 0 {
		med = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	return perf.Median{Runs: v, Median: med}
}

// ---- the scroll pass ---------------------------------------------------------

// scroll is pass one: the render side's frames inside the wheel window.
func scroll(c config) {
	raw := filepath.Join(c.dir, "raw-scroll")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		fatalf("%v", err)
	}
	a, err := startApp(c.bin,
		[]string{"--shot", "stream", "--exit-after", "15s"},
		[]string{
			"WOODY_PERF=1",
			"MYGO_FRAME_STATS=all",
			"MYGO_UNCAPPED=1",
			"MYGO_AUTOMATION=" + c.socket,
		},
		raw, filepath.Join(raw, "frames.log"))
	if err != nil {
		fatalf("start %s: %v", c.bin, err)
	}
	if err := a.waitShown(12 * time.Second); err != nil {
		fatalf("%v", err)
	}
	au := newAuto(c.socket)
	au.run("open", "--socket", c.socket)
	// Let the demo stream fill the list and the frames settle.
	time.Sleep(1500 * time.Millisecond)
	from := time.Now()
	for range c.wheels {
		au.run("wheel", "640", "400", "0", "-240")
		time.Sleep(120 * time.Millisecond)
	}
	// The last glide runs 150 ms past its wheel.
	time.Sleep(400 * time.Millisecond)
	to := time.Now()
	au.run("close")
	if err := a.waitExit(30 * time.Second); err != nil {
		fatalf("%v", err)
	}

	frames, err := parseFrames(filepath.Join(raw, "frames.log"))
	if err != nil {
		fatalf("%v", err)
	}
	reconstruct(frames)
	var in []frameLine
	for _, f := range frames {
		if !f.wall.Before(from) && !f.wall.After(to) {
			in = append(in, f)
		}
	}
	if len(in) < 10 {
		fatalf("the wheel window holds %d logged frames; the frame log is broken", len(in))
	}
	windowS := to.Sub(from).Seconds()
	durations := make([]float64, len(in))
	marks := make([]perf.Mark, len(in))
	for i, f := range in {
		durations[i] = f.ms
		marks[i] = perf.Mark{
			Name:      "perf.scroll_frame",
			ElapsedMs: int64(math.Round(f.ms)),
			Scroll:    true,
			Seq:       f.no,
			WallMs:    f.wall.UnixMilli(),
		}
	}
	summary := &perf.ScrollFrames{
		Source:   "MYGO_FRAME_STATS=all, MYGO_UNCAPPED=1; the render side's log inside the wheel window",
		Frames:   len(in),
		WindowS:  math.Round(windowS*100) / 100,
		MedianMs: quantile(durations, 0.5),
		P95Ms:    quantile(durations, 0.95),
		WorstMs:  quantile(durations, 1),
		FPS:      math.Round(float64(len(in))/windowS*10) / 10,
	}
	mergeInto(c.dir, func(f *perf.File) {
		f.Meta = &perf.Meta{Label: c.label, Measured: time.Now().Format(time.RFC3339)}
		f.ScrollFrames = summary
		// The pass's own offset annotations travel with the frames: they
		// say where the list moved while the render side logged it.
		if rawFile, err := perf.Read(filepath.Join(raw, "woody-perf.json")); err == nil {
			for _, m := range rawFile.Marks {
				if m.Name == "perf.scroll_offset" {
					f.Marks = append(f.Marks, m)
				}
			}
		}
		f.Marks = append(f.Marks, marks...)
	})
	fmt.Printf("scroll frames %d over %.2fs (%.0f fps): median %.2f ms, p95 %.2f ms, worst %.2f ms\n",
		summary.Frames, summary.WindowS, summary.FPS, summary.MedianMs, summary.P95Ms, summary.WorstMs)
}

// quantile sorts and picks; q=0.5 is the median, q=1 the worst.
func quantile(v []float64, q float64) float64 {
	s := append([]float64(nil), v...)
	sortFloats(s)
	if len(s) == 0 {
		return 0
	}
	idx := int(math.Ceil(q*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return math.Round(s[idx]*100) / 100
}

func sortFloats(v []float64) {
	// insertion sort: the slices are small and nearly ordered already.
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

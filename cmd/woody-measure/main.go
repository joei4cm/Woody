// Command woody-measure runs the measurement passes of docs/engineering/performance/perf.md against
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
	"encoding/json"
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
	case "moments":
		var c config
		c.parse(os.Args[2:])
		moments(c)
	case "clicks":
		var c config
		c.parse(os.Args[2:])
		clicks(c)
	case "merge":
		var c config
		c.parse(os.Args[2:])
		finalMerge(c)
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: woody-measure scroll|startup|moments|clicks|merge -bin APP -repo DIR -dir WORK [-label L] [-wheels N] [-runs N] [-socket PATH]")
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
	cycles int
}

func (c *config) parse(args []string) {
	c.wheels = 30
	c.runs = 3
	c.cycles = 5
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
		case "-wheels", "-runs", "-clicks":
			if i+1 >= len(args) {
				fatalf("%s needs a number", args[i])
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n <= 0 {
				fatalf("%s needs a positive number", args[i])
			}
			i++
			switch args[i-1] {
			case "-wheels":
				c.wheels = n
			case "-runs":
				c.runs = n
			case "-clicks":
				c.cycles = n
			}
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) > 0 {
		fatalf("unknown arguments %s", strings.Join(rest, " "))
	}
	if c.dir == "" {
		fatalf("-dir is required")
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

func (a *appRun) pid() int { return a.cmd.Process.Pid }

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
	fmt.Fprintf(os.Stderr, "+ mygo-automation %s\n", strings.Join(args, " "))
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
	if c.bin == "" || c.repo == "" {
		fatalf("startup needs -bin and -repo")
	}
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
		defer func(a *appRun) { _ = a.cmd.Process.Kill() }(a)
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
		// Older binaries had only the ready-to-show mark, under the
		// window.interactive name; their shown number is that same mark.
		if hasMark(f, "window.shown") {
			shown = append(shown, markOf(f, "window.shown", i))
		} else {
			shown = append(shown, markOf(f, "window.interactive", i))
		}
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

func hasMark(f perf.File, name string) bool {
	for _, m := range f.Marks {
		if m.Name == name {
			return true
		}
	}
	return false
}

// ---- the clicks pass ---------------------------------------------------------

// clicks is the click-to-response pass: five DM sends, each timed from the
// press to the frame that shows the plan. The automation socket's own round
// trip is inside the number.
func clicks(c config) {
	if c.bin == "" || c.repo == "" {
		fatalf("clicks needs -bin and -repo")
	}
	raw := filepath.Join(c.dir, "raw-clicks")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		fatalf("%v", err)
	}
	a, err := startApp(c.bin,
		[]string{"--repo", c.repo, "--fixture", "--exit-after", "60s"},
		[]string{"WOODY_PERF=1", "MYGO_AUTOMATION=" + c.socket},
		raw, filepath.Join(raw, "stderr.log"))
	if err != nil {
		fatalf("start %s: %v", c.bin, err)
	}
	defer func() { _ = a.cmd.Process.Kill() }()
	if err := a.waitShown(12 * time.Second); err != nil {
		fatalf("%v", err)
	}
	au := newAuto(c.socket)
	au.run("open", "--socket", c.socket)

	// The scripted agent's row, again: this pass must not run a real one.
	snap := au.run("snapshot", "-i")
	fake := refOf(snap, "button", "scripted fake")
	if fake == "" {
		fatalf("the snapshot shows no scripted fake row to select")
	}
	au.run("press", fake, "--settle")

	var runs []int64
	for i := 0; i < c.cycles; i++ {
		snap := au.run("snapshot", "-i")
		input := refOf(snap, "textField")
		if input == "" {
			fatalf("cycle %d: the snapshot shows no composer", i)
		}
		au.run("fill", input, "给登录补上邮箱格式校验，非法时返回 400。")
		send := au.waitSend()
		start := time.Now()
		au.run("press", send, "--settle", "--timeout", "15s")
		au.run("wait", "--text", "确认并执行", "--timeout", "15s")
		runs = append(runs, time.Since(start).Milliseconds())
		back := refOf(au.run("snapshot", "-i"), "button", "返回修改描述")
		if back == "" {
			fatalf("cycle %d: the snapshot shows no way back to the draft", i)
		}
		au.run("press", back, "--settle")
		au.waitSend() // the draft is back and ready before the next cycle
	}
	au.run("close")
	if err := a.waitExit(70 * time.Second); err != nil {
		fatalf("%v", err)
	}
	med := medianOf(runs)
	mergeInto(c.dir, func(f *perf.File) {
		f.Meta = &perf.Meta{Label: c.label, Measured: time.Now().Format(time.RFC3339)}
		f.Clicks = &perf.Clicks{
			RunsMs:   runs,
			MedianMs: med.Median,
			Note:     "press --settle of the DM send over the automation socket; the socket's round trip is in the number",
		}
	})
	fmt.Printf("click to plan frame, median %d ms over %v\n", med.Median, runs)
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

// ---- the moments pass --------------------------------------------------------

// moments is the resource pass: RSS and CPU of the process while it idles on
// an open repository, while a real task runs, and while the diff it wrote is
// on screen. The task is the scripted agent with WOODY_GO pointed at a
// wrapper that sleeps before the fixture's `go test`, so the running window
// lands inside the task on any binary this pass drives.
func moments(c config) {
	if c.bin == "" || c.repo == "" {
		fatalf("moments needs -bin and -repo")
	}
	raw := filepath.Join(c.dir, "raw-moments")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		fatalf("%v", err)
	}
	slow := filepath.Join(raw, "slowgo")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 2\nexec /snap/bin/go \"$@\"\n"), 0o755); err != nil {
		fatalf("%v", err)
	}
	a, err := startApp(c.bin,
		[]string{"--repo", c.repo, "--fixture", "--exit-after", "90s"},
		[]string{
			"WOODY_PERF=1",
			"MYGO_AUTOMATION=" + c.socket,
			"WOODY_GO=" + slow,
		},
		raw, filepath.Join(raw, "stderr.log"))
	if err != nil {
		fatalf("start %s: %v", c.bin, err)
	}
	defer func() { _ = a.cmd.Process.Kill() }()
	if err := a.waitShown(12 * time.Second); err != nil {
		fatalf("%v", err)
	}
	au := newAuto(c.socket)
	au.run("open", "--socket", c.socket)

	// Idle: the repository is open, nothing runs.
	time.Sleep(1500 * time.Millisecond)
	idle := sampleProcess(a.pid(), time.Second, "idle")

	// Send one task through the real flow — to the scripted agent, picked
	// by its row: whatever the scan selected first might be a real agent,
	// and this pass must not run one.
	snap := au.run("snapshot", "-i")
	fake := refOf(snap, "button", "scripted fake")
	if fake == "" {
		fatalf("the snapshot shows no scripted fake row to select")
	}
	au.run("press", fake, "--settle")
	snap = au.run("snapshot", "-i")
	input := refOf(snap, "textField")
	if input == "" {
		fatalf("the snapshot shows no text field to type a task into")
	}
	au.run("fill", input, "给登录补上邮箱格式校验，非法时返回 400。")
	send := au.waitSend()
	au.run("press", send, "--settle")
	au.run("wait", "--text", "确认并执行", "--timeout", "15s")
	confirm := refOf(au.run("snapshot", "-i"), "button", "确认并执行")
	if confirm == "" {
		fatalf("the snapshot shows no 确认并执行 button")
	}
	au.run("press", confirm, "--settle")

	// Running: the task is inside its test step, events still arriving.
	time.Sleep(600 * time.Millisecond)
	running := sampleProcess(a.pid(), time.Second, "running")

	au.run("wait", "--text", "差异审查", "--timeout", "45s")
	time.Sleep(500 * time.Millisecond)
	diff := sampleProcess(a.pid(), time.Second, "diff")

	au.run("close")
	if err := a.waitExit(100 * time.Second); err != nil {
		fatalf("%v", err)
	}

	mergeInto(c.dir, func(f *perf.File) {
		f.Meta = &perf.Meta{Label: c.label, Measured: time.Now().Format(time.RFC3339)}
		f.Samples = append(f.Samples, idle, running, diff)
	})
	for _, s := range []perf.Sample{idle, running, diff} {
		fmt.Printf("%s: rss %.1f MiB, cpu %.0f%% over %s\n", s.Moment, s.RSSMiB, s.CPUPct, s.Window)
	}
}

// refOf finds the first element of a role in a snapshot whose label holds
// want (a substring of the label the line quotes), and returns its ref.
func refOf(snapshot, role string, want ...string) string {
	for _, line := range strings.Split(snapshot, "\n") {
		i := strings.Index(line, "["+role+"]")
		if i < 0 {
			continue
		}
		if len(want) > 0 && !strings.Contains(labelOf(line), want[0]) {
			continue
		}
		if ref := strings.Fields(line[:i]); len(ref) > 0 {
			return strings.TrimPrefix(ref[0], "@")
		}
	}
	return ""
}

// enabledRef returns the ref of the first non-disabled element of a role
// whose label holds want, or "" when the snapshot shows none.
func enabledRef(snapshot, role, want string) string {
	for _, line := range strings.Split(snapshot, "\n") {
		i := strings.Index(line, "["+role+"]")
		if i < 0 || strings.Contains(line, "disabled") {
			continue
		}
		if !strings.Contains(labelOf(line), want) {
			continue
		}
		if ref := strings.Fields(line[:i]); len(ref) > 0 {
			return strings.TrimPrefix(ref[0], "@")
		}
	}
	return ""
}

// waitSend polls the snapshot until the DM send button is there and
// enabled: a settle can end while the view is still crossing to it.
func (a *auto) waitSend() string {
	for i := 0; i < 20; i++ {
		if ref := enabledRef(a.run("snapshot", "-i"), "button", "发送任务"); ref != "" {
			return ref
		}
		time.Sleep(200 * time.Millisecond)
	}
	fatalf("the snapshot never showed an enabled 发送任务 button")
	return ""
}

// labelOf returns the first quoted string of a snapshot line: the element's
// label. Attributes after it quote their own values, which are not labels.
func labelOf(line string) string {
	start := strings.Index(line, "\"")
	if start < 0 {
		return ""
	}
	for end := start + 1; end < len(line); end++ {
		if line[end] == '"' && line[end-1] != '\\' {
			return line[start+1 : end]
		}
	}
	return ""
}

// sampleProcess reads pid twice, Window apart, and returns what it used in
// between: the same procfs fields the app's own SampleProcess reads, taken
// from outside so any binary can be measured the same way.
func sampleProcess(pid int, window time.Duration, moment string) perf.Sample {
	start := time.Now()
	_, u1, s1, err := procUsage(pid)
	if err != nil {
		fatalf("read the process: %v", err)
	}
	time.Sleep(window)
	r2, u2, s2, err := procUsage(pid)
	if err != nil {
		fatalf("read the process: %v", err)
	}
	spent := time.Since(start)
	ticks := clockTicks()
	cpu := float64(u2-u1+s2-s1) / float64(ticks) / spent.Seconds() * 100
	if cpu < 0 {
		cpu = 0
	}
	return perf.Sample{
		Moment:    moment,
		RSSMiB:    float64(r2) / 1024,
		CPUPct:    math.Round(cpu*10) / 10,
		Window:    spent.String(),
		GPU:       "N/A",
		GPUReason: "nothing on this machine reports GPU memory per process",
	}
}

// procUsage reads VmRSS in KiB and utime and stime in clock ticks from procfs.
func procUsage(pid int) (rssKiB, utime, stime int64, err error) {
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0, 0, err
	}
	for _, line := range strings.Split(string(status), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return 0, 0, 0, fmt.Errorf("proc status VmRSS line is short")
			}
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
	if len(fields) < 13 {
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
// there and 100 otherwise.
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

// ---- the final merge ----------------------------------------------------------

// finalMerge assembles the run's marks in one place: the live session record
// from the moments pass (window.interactive, repo.open, the task's own
// marks), then the scroll pass's offset annotations and frame marks. The
// summary blocks the passes already merged stay as they are.
func finalMerge(c config) {
	session, err := perf.Read(filepath.Join(c.dir, "raw-moments", "woody-perf.json"))
	if err != nil {
		fatalf("read the moments session's marks: %v", err)
	}
	framesData, err := os.ReadFile(filepath.Join(c.dir, "raw-scroll", "scroll-frames.json"))
	if err != nil {
		fatalf("read the scroll pass's frame marks: %v", err)
	}
	var frameMarks []perf.Mark
	if err := json.Unmarshal(framesData, &frameMarks); err != nil {
		fatalf("the scroll pass's frame marks: %v", err)
	}
	offsets, err := perf.Read(filepath.Join(c.dir, "raw-scroll", "woody-perf.json"))
	if err != nil {
		fatalf("read the scroll session's marks: %v", err)
	}
	var offsetMarks []perf.Mark
	for _, m := range offsets.Marks {
		if m.Name == "perf.scroll_offset" {
			offsetMarks = append(offsetMarks, m)
		}
	}
	mergeInto(c.dir, func(f *perf.File) {
		marks := session.Marks
		marks = append(marks, offsetMarks...)
		marks = append(marks, frameMarks...)
		f.Marks = marks
	})
	fmt.Printf("merged marks: %d from the live session, %d offset annotations, %d scroll frames\n",
		len(session.Marks), len(offsetMarks), len(frameMarks))
}

// ---- the scroll pass ---------------------------------------------------------

// scroll is pass one: the render side's frames inside the wheel window.
func scroll(c config) {
	if c.bin == "" || c.repo == "" {
		fatalf("scroll needs -bin and -repo")
	}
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
	defer func() { _ = a.cmd.Process.Kill() }()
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
	// The frame marks wait in their own file for the final merge, which
	// assembles the marks of the whole run in one place.
	aux, err := json.Marshal(marks)
	if err != nil {
		fatalf("%v", err)
	}
	if err := os.WriteFile(filepath.Join(raw, "scroll-frames.json"), aux, 0o644); err != nil {
		fatalf("%v", err)
	}
	mergeInto(c.dir, func(f *perf.File) {
		f.Meta = &perf.Meta{Label: c.label, Measured: time.Now().Format(time.RFC3339)}
		f.ScrollFrames = summary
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

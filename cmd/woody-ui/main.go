// Command woody-ui is the native window.
//
//	woody-ui                          opens the workbench
//	woody-ui --shot <name> --out <f>   draws one fixed screen and saves a PNG
//
// WOODY_PERF=1 writes woody-perf.json, including window.interactive, before
// the process returns. A shot name is dm, review, conflict, provider,
// stream or icons.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/app"
	"woody/internal/locale"
	"woody/internal/perf"
	"woody/internal/windowframe"
)

func main() {
	shot := flag.String("shot", "", "fixed screen: dm, review, conflict, provider, stream, icons")
	dark := flag.Bool("dark", false, "draw in the dark appearance")
	density := flag.String("density", "", "spacing preset: compact, standard, comfortable")
	out := flag.String("out", "", "PNG path; with --shot, capture and exit")
	width := flag.Int("width", 1280, "window width in dp")
	height := flag.Int("height", 800, "window height in dp")
	exitAfter := flag.Duration("exit-after", 0, "exit after this long, for measurement")
	repo := flag.String("repo", "", "repository to open on start")
	fixture := flag.Bool("fixture", false, "show the scripted fake agent (measurement only)")
	sample := flag.String("sample", "", "record the process at one moment: idle, running or diff")
	sampleOut := flag.String("sample-out", "", "JSON file the sample is appended to")
	service := flag.Bool("host-service", false, "run an authorized Linux host without a window")
	flag.Parse()

	defer func() {
		if os.Getenv("WOODY_PERF") == "1" {
			_ = perf.Flush("")
		}
	}()
	perf.MarkStart("window.interactive")
	// window.shown ends at the ready-to-show callback, one caliber older
	// runs compare with; window.interactive ends in the view, at the first
	// frame that built the open-repository control.
	perf.MarkStart("window.shown")

	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	store := filepath.Join(home, ".woody", "providers.json")
	desktop := *shot == "" && !*fixture && os.Getenv("WOODY_FIXTURE") != "1" && *sample == "" && *exitAfter == 0
	if *service && (runtime.GOOS != "linux" || !desktop || *repo != "") {
		fmt.Fprintln(os.Stderr, "Use --host-service alone on Linux")
		os.Exit(2)
	}
	if desktop {
		if !*service {
			mygo.App.SetName("Woody")
			if !mygo.App.RequestSingleInstanceLock() {
				return
			}
		}
		release, e := claimHome(filepath.Dir(store))
		if e != nil {
			fmt.Fprintln(os.Stderr, "Cannot own Woody data directory. Check the running host service.", e)
			os.Exit(2)
		}
		defer release()
	}
	if *service {
		os.Exit(hostService(app.NewModel(store)))
	}
	m := app.NewModel(store)
	defer m.CloseSharing()
	if *shot != "" {
		m.SetDemo(*shot)
		m.SetDark(*dark)
	}
	if *density != "" {
		m.SetDensity(*density)
	}
	if *fixture || os.Getenv("WOODY_FIXTURE") == "1" {
		m.SetFixture(true)
	}

	var win *mygo.Window
	locale.Configure()
	mygo.App.WhenReady(func() {
		if *dark {
			mygo.Theme.SetSource(mygo.ThemeDark)
		}
		if desktop {
			m.ConfigureResident(mygo.App.OpenAtLogin(), mygo.App.SetOpenAtLogin, notify)
		}
		opts := mygo.WindowOptions{
			Hidden:  desktop && m.Background() && mygo.App.WasOpenedAtLogin(),
			Title:   "Woody",
			Width:   *width,
			Height:  *height,
			Content: ui.View(m.View),
		}
		if desktop {
			windowframe.Configure(&opts, 40)
		}
		win = mygo.NewWindow(opts)
		if desktop {
			installResident(win, m)
		}
		m.OnFrame(func() { win.Invalidate() })
		shown := false
		note := func() {
			if shown {
				return
			}
			shown = true
			// The window can be seen; the open-repository control's own
			// in-interface mark already ended window.interactive in the
			// view. The binary is prebuilt, so the number holds no
			// compile time.
			perf.MarkEnd("window.shown")
			fmt.Println("WOODY_UI_SHOWN")
			// A demo screen keeps moving, so a measurement sees live frames.
			go m.PumpDemo()
			if *shot != "" && *out != "" {
				time.AfterFunc(600*time.Millisecond, func() { capture(win, *out) })
			}
		}
		win.OnReadyToShow(note)
		win.OnShow(note)
		if *shot == "" && *repo == "" && desktop {
			*repo = m.SharedProject()
		}
		if *shot == "stream" {
			m.SetDemoLong(true)
		}
		m.Startup(*repo, *shot == "")
		if *exitAfter > 0 {
			time.AfterFunc(*exitAfter, mygo.App.Quit)
		}
		if *sample != "" {
			go sampleResources(*sample, *sampleOut)
		}
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("WOODY_UI_EXIT")
}

// sampleResources records the process one second after the window is up, so
// the reading is of the screen asked for rather than of startup, and appends
// it to the JSON file. The window keeps running; the measurement stops it.
func sampleResources(moment, path string) {
	time.Sleep(time.Second)
	s, err := perf.SampleProcess(moment, time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sample:", err)
		return
	}
	var got []perf.Sample
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &got)
	}
	got = append(got, s)
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "sample:", err)
		return
	}
	if err := os.WriteFile(path, append(data, byte(10)), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "sample:", err)
		return
	}
	fmt.Printf("WOODY_UI_SAMPLE %s rss %.0f cpu %.0f\n", moment, s.RSSMiB, s.CPUPct)
}

// capture saves the window and exits. It runs on the main thread.
func capture(win *mygo.Window, path string) {
	png, err := win.CapturePage()
	if err != nil {
		fmt.Fprintln(os.Stderr, "capture:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(path, png, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}
	fmt.Println("WOODY_UI_SHOT", path)
	mygo.App.Quit()
}

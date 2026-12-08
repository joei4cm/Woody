// Command woody-ui is the native window.
//
//	woody-ui                          opens the workbench
//	woody-ui --shot <name> --out <f>   draws one fixed screen and saves a PNG
//
// WOODY_PERF=1 writes woody-perf.json, including window.interactive, before
// the process returns. A shot name is dm, review, conflict, provider or stream.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/app"
	"woody/internal/perf"
)

func main() {
	shot := flag.String("shot", "", "fixed screen: dm, review, conflict, provider, stream")
	dark := flag.Bool("dark", false, "draw in the dark appearance")
	out := flag.String("out", "", "PNG path; with --shot, capture and exit")
	exitAfter := flag.Duration("exit-after", 0, "exit after this long, for measurement")
	repo := flag.String("repo", "", "repository to open on start")
	flag.Parse()

	defer func() {
		if os.Getenv("WOODY_PERF") == "1" {
			_ = perf.Flush("")
		}
	}()
	perf.MarkStart("window.interactive")

	store := filepath.Join(os.Getenv("HOME"), ".woody", "providers.json")
	m := app.NewModel(store)
	if *shot != "" {
		m.SetDemo(*shot)
		m.SetDark(*dark)
	}

	var win *mygo.Window
	mygo.App.WhenReady(func() {
		if *dark {
			mygo.Theme.SetSource(mygo.ThemeDark)
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "Woody",
			Width:   1280,
			Height:  800,
			Content: ui.View(m.View),
		})
		m.OnFrame(func() { win.Invalidate() })
		shown := false
		note := func() {
			if shown {
				return
			}
			shown = true
			perf.MarkEnd("window.interactive")
			fmt.Println("WOODY_UI_SHOWN")
			// A demo screen keeps moving, so a measurement sees live frames.
			go m.PumpDemo()
			if *shot != "" && *out != "" {
				time.AfterFunc(600*time.Millisecond, func() { capture(win, *out) })
			}
		}
		win.OnReadyToShow(note)
		win.OnShow(note)
		if *shot == "" {
			m.ScanAgents()
		}
		if *shot == "stream" {
			m.SetDemoLong(true)
		}
		if *repo != "" {
			m.OpenRepo(*repo)
		}
		if *exitAfter > 0 {
			time.AfterFunc(*exitAfter, mygo.App.Quit)
		}
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("WOODY_UI_EXIT")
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

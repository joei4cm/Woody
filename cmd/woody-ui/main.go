// Command woody-ui is the native-window smoke test: one window, one line
// of text, then a normal exit. It does not open a repository.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/perf"
)

func main() {
	defer func() {
		if os.Getenv("WOODY_PERF") == "1" {
			_ = perf.Flush("")
		}
	}()
	perf.MarkStart("window.interactive")
	mygo.App.WhenReady(func() {
		var shown bool
		note := func() {
			if shown {
				return
			}
			shown = true
			perf.MarkEnd("window.interactive")
			fmt.Println("WOODY_UI_SHOWN")
			time.AfterFunc(300*time.Millisecond, mygo.App.Quit)
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:  "Woody",
			Width:  480,
			Height: 240,
			Content: ui.View(func(c *ui.Context) {
				ui.Column(c).Fill().Center().Children(func() {
					ui.Text(c, "Woody")
				})
			}),
		})
		w.OnReadyToShow(note)
		w.OnShow(note)
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("WOODY_UI_EXIT")
}

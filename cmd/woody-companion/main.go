// Woody Companion uses the same native view on desktop, phone and tablet.
// It has no local agent, workspace, terminal or repository dependencies.
package main

import (
	"fmt"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/companion"
	"woody/internal/locale"
)

func main() {
	locale.Configure()
	mygo.App.WhenReady(func() {
		m := companion.New()
		mygo.App.OnDidResignActive(m.Suspend)
		mygo.App.OnDidBecomeActive(m.Wake)
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { m.Suspend() })
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			m.LoadAppearance(dir)
		}
		win := mygo.NewWindow(mygo.WindowOptions{Title: "Woody Companion", Width: 980, Height: 740, Content: ui.View(m.View)})
		m.Refresh = func() { win.Invalidate() }
		m.RestoreTrusted(mygo.Secrets.Service("woody-companion"))
		setupPush(m)
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

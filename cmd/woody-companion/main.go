// Bullseye uses the same native view on desktop, phone and tablet.
// It has no local agent, workspace, terminal or repository dependencies.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/companion"
	"woody/internal/locale"
	"woody/internal/windowframe"
)

func main() {
	// mygo derives PathUserData (including locale and draft checkpoints)
	// from the display name. Continue using an existing profile in place.
	if root, err := mygo.App.Path(mygo.PathAppData); err == nil {
		if dir := existingProfile(root); dir != "" {
			mygo.App.SetPath(mygo.PathUserData, dir)
		}
	}
	mygo.App.SetName(companion.AppName)
	locale.Configure()
	mygo.App.WhenReady(func() {
		m := companion.New()
		mygo.App.OnDidResignActive(m.Suspend)
		mygo.App.OnDidBecomeActive(m.Wake)
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { m.Suspend() })
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			m.LoadAppearance(dir)
		}
		opts := mygo.WindowOptions{Title: companion.AppName, Width: 980, Height: 740, Content: ui.View(m.View)}
		windowframe.Configure(&opts, 48)
		win := mygo.NewWindow(opts)
		m.Refresh = func() { win.Invalidate() }
		m.EnableJoining(win)
		m.RestoreTrusted(mygo.Secrets.Service("woody-companion"))
		setupPush(m)
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Prefer an existing Bullseye profile. Never copy or merge device credentials.
func existingProfile(root string) string {
	for _, name := range []string{companion.AppName, "Woody Companion", "woody-companion"} {
		dir := filepath.Join(root, name)
		if st, err := os.Lstat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	return ""
}

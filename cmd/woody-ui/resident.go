package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"woody/internal/app"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

func hostService(m *app.Model) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer m.CloseSharing()
	m.ConfigureResident(false, nil, nil)
	if err := m.StartHost(ctx); err != nil {
		if ctx.Err() != nil {
			return 0
		}
		fmt.Fprintln(os.Stderr, "Woody:", err)
		return 2
	}
	fmt.Println("WOODY_HOST_READY")
	<-ctx.Done()
	return 0
}

func notify(a link.Alert) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return mygo.NewNotification(mygo.NotificationOptions{ID: a.ID, Title: "Woody", Group: "Woody", Body: locale.Text(mygo.App.Locale(), a.Label())}).ShowContext(ctx)
}
func installResident(win *mygo.Window, m *app.Model) {
	show := func() { win.Show(); win.Focus() }
	quitting := false
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	win.OnClose(func(e *mygo.CloseEvent) {
		m.EndComputerUse()
		if !quitting && m.Background() {
			e.PreventDefault()
			win.Hide()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) { show() })
	mygo.App.OnActivate(func(visible bool) {
		if !visible {
			show()
		}
	})
	mygo.App.OnNotificationClick(func(id string) { m.OpenNotification(id); show() })
	// Reopening the app also works on desktops without a tray extension.
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Woody", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
		mygo.Separator(), {Role: mygo.RoleQuit},
	})
	if tray, err := mygo.NewTray(mygo.TrayOptions{ID: "woody", Icon: assets.TrayIcon, ToolTip: "Woody", Menu: menu}); err == nil {
		tray.OnClick(show)
		win.OnClosed(tray.Destroy)
	}
}

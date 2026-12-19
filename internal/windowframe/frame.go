// Package windowframe keeps native window controls clear of workbench actions.
package windowframe

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Configure runs on the UI thread once GTK has initialized. mygo rounds
// transparent Linux windows, dropping the radius on maximize/fullscreen.
// Other platforms keep system decorations and their native corner policies.
func Configure(opts *mygo.WindowOptions, height int) {
	if !compositedLinux() {
		return
	}
	opts.TitleBarStyle = mygo.TitleBarHidden
	opts.TitleBarHeight = height
	opts.Transparent = true
	opts.CornerRadius = 14
}

// Header only enables window dragging in a client-side title bar.
func Header(c *ui.Context, height, padding float32) ui.Element {
	bar := c.TitleBar()
	row := ui.Row(c).Height(max(bar.Height, height)).Padding(0, padding+bar.Right, 0, padding+bar.Left)
	if bar.Height > 0 {
		row = row.DragWindow()
	}
	return row
}

func Width(c *ui.Context, width float32) float32 {
	bar := c.TitleBar()
	return max(0, width-bar.Left-bar.Right)
}

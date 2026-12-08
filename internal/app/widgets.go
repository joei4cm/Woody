package app

import "github.com/egoist/mygo/ui"

// iconText is a mono icon followed by a label, both in the current text color.
func iconText(c *ui.Context, svg *ui.SVG, label string, size float32) {
	ui.Row(c).Gap(c.Theme().Space(1.5)).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, svg).FontSize(size)
		ui.Text(c, label).SingleLine()
	})
}

// banner is a full-width note. tone is "info", "warn", "bad" or "good".
// The semantic colors come from the tokens, so light and dark share it.
func banner(c *ui.Context, p paint, tone, title, body string) {
	bg, fg, edge := p.infoBg, p.ink, p.line
	icon := iconUnverified
	switch tone {
	case "warn":
		bg, fg, edge = p.amberBg, p.amber, p.amberEdge
		icon = iconUnverified
	case "bad":
		bg, fg, edge = p.redBg, p.red, p.redEdge
		icon = iconConflict
	case "good":
		bg, fg, edge = p.greenBg, p.green, p.greenEdge
		icon = iconReady
	default:
		fg = p.info
	}
	ui.Row(c).Padding(p.spacing, p.spacing*1.5).Gap(p.spacing).AlignItems(ui.Start).
		Radius(p.radius).Background(bg).Border(1, edge).Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(fg)
		ui.Column(c).Gap(p.spacing / 2).Grow(1).Children(func() {
			if title != "" {
				ui.Text(c, title).Bold().TextColor(fg)
			}
			if body != "" {
				ui.Text(c, body).TextColor(p.ink)
			}
		})
	})
}

// sectionLabel is the small heading above a group.
func sectionLabel(c *ui.Context, p paint, text string) {
	ui.Text(c, text).FontSize(11).Bold().TextColor(p.ink3)
}

// pill is a small status chip: text on a tinted ground.
func pill(c *ui.Context, text string, fg, bg, edge ui.Color) {
	ui.Text(c, text).FontSize(11).TextColor(fg).FontFeatures("tnum").
		Padding(1, 6).Radius(5).Background(bg).Border(1, edge)
}

// countText draws a number in tabular figures.
func countText(c *ui.Context, text string, col ui.Color) {
	ui.Text(c, text).Font("monospace").FontFeatures("tnum").TextColor(col)
}

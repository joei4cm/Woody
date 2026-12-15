package app

import (
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
)

// iconText is a mono icon followed by a label, both in the current text
// color. The gap is the shared 6dp: icon-and-text pairs across buttons and
// titles keep one rhythm (Peter's icon/type audit, item 7).
func iconText(c *ui.Context, svg *ui.SVG, label string) {
	ui.Row(c).Gap(6).Center().Children(func() {
		assets.Symbol(c, svg)
		ui.Text(c, label).FontSize(13).SingleLine()
	})
}

// banner is a full-width note. tone is "info", "warn", "bad" or "good".
// The semantic colors come from the tokens, so light and dark share it.
// The title row centers icon and text on one midline, and the body aligns
// its left edge with the title text (icon 16dp + gap 6dp), so a multi-line
// test failure no longer starts at a random half-indent.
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
	assets.Enter(c, ui.Column(c)).Padding(p.spacing, p.spacing*1.5).Gap(p.spacing/2).
		Radius(p.radius).Background(bg).Border(1, edge).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, icon).TextColor(fg)
			if title != "" {
				ui.Text(c, title).Bold().TextColor(fg).SingleLine()
			}
		})
		if body != "" {
			ui.Text(c, body).TextColor(p.ink).PaddingLeft(22)
		}
	})
}

// sectionLabel is the small heading above a group.
func sectionLabel(c *ui.Context, p paint, text string) {
	ui.Text(c, text).FontSize(11).Bold().TextColor(p.ink3)
}

// pill is a small status chip: text on a tinted ground.
func pill(c *ui.Context, text string, fg, bg, edge ui.Color) {
	ui.Box(c).Height(22).Padding(0, 7).Radius(6).Background(bg).Border(1, edge).Center().Children(func() {
		ui.Text(c, text).SingleLine().FontSize(11).TextColor(fg).FontFeatures("tnum")
	})
}

// countText draws a number in tabular figures.
func countText(c *ui.Context, text string, col ui.Color) {
	ui.Text(c, text).FontFeatures("tnum").TextColor(col)
}

const formFieldGroupGap float32 = 12

func singleInput(c *ui.Context, value *string, d density, p paint) ui.Element {
	return ui.TextInput(c, value).Height(d.controlHeight()).Padding(0, 9).Radius(6).
		Border(1, p.control).Background(p.elevated)
}

func formField(c *ui.Context, p paint, label, hint string, control func()) {
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(12.5).Bold()
		control()
		if hint != "" {
			ui.Text(c, hint).FontSize(11.5).TextColor(p.ink3)
		}
	})
}

func statusColors(p paint, s string) (ui.Color, ui.Color) {
	switch s {
	case "kept":
		return p.green, p.greenBg
	case "failed":
		return p.red, p.redBg
	case "reviewing", "planned":
		return p.amber, p.amberBg
	case "running", "planning":
		return p.info, p.infoBg
	default:
		return p.ink2, p.subtle
	}
}

func statusPill(c *ui.Context, p paint, s string) {
	fg, bg := statusColors(p, s)
	pill(c, locale.T(c, taskStatusLabel(s)), fg, bg, bg)
}

package assets

import (
	"github.com/egoist/mygo/ui"
)

// SectionTab uses the same baseline indicator on desktop and tablet.
// On phone the labels stack below their icons and the hit area stays large.
func SectionTab(c *ui.Context, icon *ui.SVG, label string, active, stacked bool, width, height float32) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Center().Gap(5).Height(height).Label(label)
	if width == 0 {
		b.Basis(0).Grow(1)
	} else {
		b.Width(width)
	}
	fg := t.TextMuted
	if active {
		fg = t.Accent
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		if stacked {
			ui.Column(c).Center().Gap(2).Children(func() {
				ui.Icon(c, icon).FontSize(18).TextColor(fg)
				ui.Text(c, label).FontSize(11).TextColor(fg).SingleLine()
			})
		} else {
			ui.Icon(c, icon).FontSize(15).TextColor(fg)
			text := ui.Text(c, label).FontSize(13).TextColor(fg).SingleLine()
			if active {
				text.Bold()
			}
		}
		if active {
			mark := ui.Box(c).Absolute().Height(2).Background(t.Accent).Radius(1)
			if stacked {
				mark.Top(0).LeftPercent(34).RightPercent(34)
			} else {
				mark.Left(7).Right(7).Bottom(0)
			}
		}
	})
	return b.Clicked()
}

// Prompt is the only filled message in a normal exchange.
func Prompt(c *ui.Context, body, quote string, width float32) {
	t := c.Theme()
	ui.Column(c).MaxWidthPercent(width).Shrink(1).Gap(5).Padding(8, 12).Radius(12).Background(t.SurfaceHover).Children(func() {
		QuoteStrip(c, quote, t.TextMuted)
		ui.Text(c, body).FontSize(14).LineHeight(1.45).TextColor(t.Text).Selectable()
	})
}

func Composer(c *ui.Context) ui.Element {
	t := c.Theme()
	box := ui.Column(c).Padding(8, 9, 6, 9).Gap(3).Radius(13).Background(t.Surface).Border(1, t.Border.Mix(t.TextMuted, .16)).Shadow(0, 2, 6, 0, ui.RGBA(14, 24, 36, .045))
	if box.FocusWithin() || c.Preferences().HighContrast {
		box.Border(1, t.Accent)
	}
	return box
}

// Keep the visible circle small independently of the touch target.
func Send(c *ui.Context, icon *ui.SVG, label, hint string, disabled bool, target float32) bool {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Tooltip(hint).Size(target, target).Center().Disabled(disabled).DimDisabled(false)
	bg, fg := t.Accent, t.AccentText
	if disabled {
		bg, fg = t.SurfaceHover, t.TextMuted
	} else if b.Hovered() {
		bg = t.AccentHover
	}
	b.Children(func() {
		d := min(target, float32(32))
		ui.Box(c).Size(d, d).Radius(d / 2).Background(bg).Center().Children(func() {
			ui.Icon(c, icon).FontSize(16).TextColor(fg)
		})
	})
	return b.Clicked() && !disabled
}

// ReadingInset caps line length on large displays, including focus mode.
func ReadingInset(available, minimum float32) float32 {
	return max(minimum, (available-728)/2)
}

// DraftHeight follows wrapped lines up to the viewport budget. Very large
// pastes use the scrollable editor directly without a second text layout.
func DraftHeight(c *ui.Context, text string, width, font, limit float32) float32 {
	if len(text) > 2048 {
		return limit
	}
	if text == "" {
		return min(limit, 32)
	}
	_, height := c.MeasureText(max(80, width), ui.Span{Font: FontUI, Size: font, Text: text + " "})
	return min(limit, max(32, height+9))
}

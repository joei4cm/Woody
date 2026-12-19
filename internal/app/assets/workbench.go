package assets

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// SectionTab keeps the visual selection inside the full hit target.
func (fonts Typefaces) SectionTab(c *ui.Context, icon *ui.SVG, label string, active, stacked bool, width, height float32) bool {
	t := c.Theme()
	b := Control(c).Role(ui.RoleTab).AccessSelected(active).Center().Gap(5).Height(height).Label(label).Tooltip(label)
	if width == 0 {
		b.Basis(0).Grow(1)
	} else {
		b.Width(width)
	}
	fg := t.TextMuted
	if active {
		fg = t.Accent
	}
	b.Children(func() {
		if stacked {
			ui.Column(c).Shrink(1).Center().Gap(2).Children(func() {
				dot := Feedback(c, ui.Box(c).Size(40, 24).Radius(9).Center())
				if active || b.Hovered() {
					dot.Background(t.SurfacePressed)
				}
				dot.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
				ui.Text(c, label).FontSize(LabelSize(c, 11)).TextColor(fg).SingleLine()
			})
			return
		}
		compact := false
		if width > 0 {
			tw, _ := c.MeasureText(600, ui.Span{Font: c.Theme().Font, Size: LabelSize(c, 13), Weight: 500, Text: label, LetterSpacing: fonts.Spacing(label)})
			compact = tw+35 > width
		}
		item := Feedback(c, ui.Row(c)).Shrink(1).Center().Gap(5).Radius(7).Height(min(height, 30)).Padding(0, 7)
		if active {
			item.Background(t.SurfacePressed)
		} else if b.Hovered() {
			item.Background(t.SurfaceHover)
		}
		item.Children(func() {
			PressIcon(c, b, icon).TextColor(fg)
			if compact {
				return
			}
			text := ui.Text(c, label).LetterSpacing(fonts.Spacing(label)).Shrink(1).FontSize(LabelSize(c, 13)).TextColor(fg).SingleLine()
			if active {
				text.FontWeight(500)
			}
		})
	})
	return b.Clicked()
}

// Prompt is the only filled message in a normal exchange.
func (fonts Typefaces) Prompt(c *ui.Context, body, quote string, width float32) {
	t := c.Theme()
	ui.Column(c).MaxWidthPercent(width).Shrink(1).Gap(5).Padding(7, 12).Radius(10).Background(t.SurfaceHover).Children(func() {
		QuoteStrip(c, quote, t.TextMuted)
		switch {
		case isPatch(body):
			fonts.Patch(c, body)
		case strings.Contains(body, "```") || strings.Contains(body, "~~~") || strings.Count(body, "`") >= 2:
			fonts.Answer(c, body, false)
		default:
			ui.Text(c, body).Font(c.Theme().Font).FontSize(proseSize(c)).LineHeight(1.52).TextColor(t.Text).Selectable()
		}
	})
}

func InputBorder(c *ui.Context) ui.Color {
	t := c.Theme()
	if c.Preferences().HighContrast {
		return t.Border
	}
	return t.TextMuted.Mix(t.Surface, .28)
}

func Composer(c *ui.Context) ui.Element {
	t := c.Theme()
	edge := InputBorder(c)
	if !c.Preferences().HighContrast {
		edge = edge.Mix(t.Surface, .47)
	}
	box := Feedback(c, ui.Column(c)).Padding(7, 10, 6, 10).Gap(2).Radius(14).Background(t.Surface).Border(1, edge).Shadow(0, 3, 10, 0, ui.RGBA(14, 24, 36, .055))
	if box.FocusWithin() || c.Preferences().HighContrast {
		box.Border(1, t.Accent).Shadow(0, 0, 0, 3, t.Accent.Alpha(.09))
	}
	return box
}

// Keep the visible arrow small independently of the touch target.
func Send(c *ui.Context, icon *ui.SVG, label, hint string, disabled bool, target float32) bool {
	t := c.Theme()
	b := Control(c).Label(label).Tooltip(hint).Size(target, target).Center().Disabled(disabled).DimDisabled(false)
	bg, fg := t.Text, t.Surface
	if disabled {
		bg, fg = t.SurfaceHover, t.TextMuted
	} else if b.Hovered() {
		bg = t.TextMuted
	}
	b.Children(func() {
		d := min(target, float32(32))
		ui.Box(c).Size(d, d).Radius(9).Background(bg).Center().Children(func() {
			PressIcon(c, b, icon).TextColor(fg)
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
	_, height := c.MeasureText(max(80, width), ui.Span{Font: c.Theme().Font, Size: font, Text: text + " "})
	return min(limit, max(32, height+9))
}

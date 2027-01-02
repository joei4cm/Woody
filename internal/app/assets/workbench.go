package assets

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// SectionTab keeps the visual selection inside the full hit target.
func (fonts Typefaces) SectionTab(c *ui.Context, icon *ui.SVG, label string, active, stacked bool, width, height float32) bool {
	b := Control(c).Role(ui.RoleTab).AccessSelected(active).Center().Gap(5).Height(height).Label(label).Tooltip(label)
	if width == 0 {
		b.Basis(0).Grow(1)
	} else {
		b.Width(width)
	}
	var fg ui.Color
	b.Children(func() {
		if stacked {
			ui.Column(c).Shrink(1).Center().Gap(2).Children(func() {
				dot := Feedback(c, ui.Box(c).Size(44, 24).Radius(12).Center())
				fg = Selection(c, b, dot, active)
				dot.Children(func() { TabInk(c, b, active, icon, fg) })
				ui.Text(c, label).FontSize(LabelSize(c, 11)).TextColor(fg).SingleLine()
			})
			return
		}
		compact := false
		if width > 0 {
			tw, _ := c.MeasureText(600, ui.Span{Font: c.Theme().Font, Size: LabelSize(c, 13), Weight: 500, Text: label, LetterSpacing: fonts.Spacing(label)})
			compact = tw+35 > width
		}
		item := Feedback(c, ui.Row(c)).Shrink(1).Center().Gap(5).Radius(8).Height(min(height, 25)).Padding(0, 7)
		fg = Selection(c, b, item, active)
		item.Children(func() {
			TabInk(c, b, active, icon, fg)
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
	ui.Column(c).MaxWidthPercent(width).Shrink(1).Gap(5).Padding(8, 13).Radius(14).Background(t.Surface.Mix(t.Accent, .085)).InsetShadow(0, 0, 0, 1, t.Accent.Alpha(.085)).Children(func() {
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

// A quiet outline at rest, with one consistent focus treatment across form fields.
func Field(c *ui.Context, value *string, height float32) ui.Element {
	t := c.Theme()
	field := Feedback(c, ui.TextInput(c, value)).Height(height).Padding(0, 9).Radius(7).Background(t.Surface)
	edge := InputBorder(c)
	if field.Focused() {
		edge = t.Accent
		if !c.Preferences().HighContrast && !c.Preferences().ReduceTransparency {
			field.Shadow(0, 0, 0, 2, t.Accent.Alpha(.10))
		}
	} else if !c.Preferences().HighContrast && !field.Hovered() {
		edge = edge.Mix(t.Surface, .48)
	}
	return field.Border(1, edge)
}

func Composer(c *ui.Context) ui.Element {
	t := c.Theme()
	edge := InputBorder(c)
	if !c.Preferences().HighContrast {
		edge = edge.Mix(t.Surface, .66)
	}
	box := Feedback(c, ui.Column(c)).Padding(8, 10, 6, 10).Gap(2).Radius(17).Background(t.Surface).Border(1, edge)
	if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
		box.Shadow(0, 5, 18, -3, ui.RGBA(14, 24, 36, .105)).InsetShadow(0, 1, 0, 0, t.Surface.Alpha(.24))
	}
	if box.FocusWithin() || c.Preferences().HighContrast {
		box.Border(1, t.Accent)
		if !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
			box.Shadow(0, 2, 10, 1, t.Accent.Alpha(.15)).InsetShadow(0, 0, 0, 1, t.Accent.Alpha(.08))
		}
	}
	return box
}

// Keep the visible arrow small independently of the touch target.
func Send(c *ui.Context, icon *ui.SVG, label, hint string, disabled bool, target float32) bool {
	b := Control(c).Label(label).Tooltip(hint).Size(target, target).Center().Disabled(disabled).DimDisabled(false)
	b.Children(func() {
		d := min(target, float32(28))
		if target >= 48 {
			d = 32
		}
		face := Feedback(c, ui.Box(c).Size(d, d).Radius(d/2).Center())
		if c.WindowActive() && !c.Preferences().ReduceMotion {
			scale := float32(1)
			if disabled {
				scale = .90
			} else if b.Pressed() {
				scale = .93
			}
			value := b.Animate("send-ready", scale, FeedbackTime)
			face.TransformOrigin(.5, .5).Scale(value, value)
		}
		fg := actionPaint(c, b, face, true, disabled)
		face.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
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

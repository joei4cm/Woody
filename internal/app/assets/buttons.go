package assets

import "github.com/egoist/mygo/ui"

// ActionFace paints inside the pointer target. The label and focus ring stay
// still as the rim and shadow change on press. Call before adding content.
func ActionFace(c *ui.Context, target ui.Element, primary, disabled bool, inset, radius float32) ui.Color {
	face := ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Left(0).Right(0).Top(inset).Bottom(inset).Radius(radius)
	return actionPaint(c, target, face, primary, disabled)
}

func actionPaint(c *ui.Context, target, face ui.Element, primary, disabled bool) ui.Color {
	t := c.Theme()
	prefs := c.Preferences()
	ink, base, edge := t.Text, t.Surface, t.Border.Mix(t.TextMuted, .18)
	if primary {
		ink, base = t.AccentText, t.Accent
		edge = base.Mix(t.Text, .26)
	}
	if disabled {
		face.Background(t.SurfaceHover)
		if prefs.HighContrast {
			face.Border(1, t.TextMuted)
		}
		return t.TextMuted
	}
	pressed := target.Pressed()
	if prefs.HighContrast {
		if pressed {
			ink, base = base, ink
		}
		face.Background(base).Border(1, ink)
		return ink
	}
	hot := target.Hovered() || target.Focused()
	if !primary {
		base = t.Surface
		edge = t.Border.Mix(t.TextMuted, .11)
	}
	if hot {
		if primary {
			base = base.Mix(t.AccentHover, .55)
		} else {
			edge = edge.Mix(t.Accent, .38)
			base = base.Mix(t.SurfacePressed, .28)
		}
	}
	if pressed {
		if primary {
			base = t.AccentHover
		} else {
			base = t.SurfacePressed
		}
		edge = edge.Mix(t.Text, .18)
	}
	face.Border(1, edge)
	if prefs.ReduceTransparency {
		face.Background(base)
		return ink
	}
	// Use a shallow falloff. Keep the lightest part of a filled action
	// close to the theme's contrast-tested accent.
	white, black := ui.RGB(255, 255, 255), ui.RGB(0, 0, 0)
	top, bottom := base, base.Mix(t.Text, .032)
	rim := float32(.72)
	if t.Dark {
		top, bottom = base.Mix(white, .085), base.Mix(white, .034)
		rim = .05
	}
	if primary {
		top, bottom = base, base.Mix(black, .145)
		rim = .23
		if t.Dark {
			top, bottom = base.Mix(white, .14), base
		}
	}
	if pressed {
		face.Gradient(bottom, top, 180).InsetShadow(0, 1, 2, 0, black.Alpha(.16))
	} else {
		// Draw depth entirely inside the face. A drop shadow would enlarge
		// the apparent height even when the pointer target is unchanged.
		Feedback(c, face).Gradient(top, bottom, 180).InsetShadow(0, 1, 0, 0, white.Alpha(rim))
	}
	return ink
}

// iconFace keeps the tint around the glyph, including on touch toolbars.
func iconFace(c *ui.Context, target ui.Element, size float32, tint ui.Color) {
	inset := max(0, (size-28)/2)
	if target.Pressed() {
		tint = c.Theme().SurfacePressed
	} else if target.Hovered() || target.Focused() {
		tint = tint.Mix(c.Theme().Text, .07)
	}
	face := ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Left(inset).Right(inset).Top(inset).Bottom(inset).Radius(7)
	Feedback(c, face).Background(tint)
}

// Selection is quieter than a command. A fine edge separates it from hover.
func Selection(c *ui.Context, target, face ui.Element, selected bool) ui.Color {
	t := c.Theme()
	if selected {
		edge := t.Accent.Mix(t.Surface, .77)
		if c.Preferences().HighContrast {
			edge = t.Accent
		}
		face.Background(t.SurfacePressed).InsetShadow(0, 0, 0, 1, edge)
		if target.Pressed() {
			face.Background(t.SurfacePressed.Mix(t.Accent, .14))
		}
		return t.Accent
	}
	if target.Pressed() {
		face.Background(t.SurfacePressed)
		return t.Text
	}
	if target.Hovered() || target.Focused() {
		face.Background(t.SurfaceHover)
		return t.Text
	}
	return t.TextMuted
}

// TouchChoice leaves room for a second line when labels wrap.
func TouchChoice(c *ui.Context, name, label string, active bool, size float32) ui.Element {
	b := Control(c).Label(name).Tooltip(name).Role(ui.RoleRadio).Checked(active).Grow(1).Basis(0).MinHeight(48).Padding(13, 4).Radius(8).Center()
	b.Children(func() {
		face := Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(10).Bottom(10).Left(0).Right(0).Radius(6))
		fg := Selection(c, b, face, active)
		ui.Text(c, label).FontSize(LabelSize(c, size)).Shrink(1).TextAlign(ui.Center).TextColor(fg)
	})
	return b
}

// TouchAction keeps a 48 dp input target around a 28 dp single-line face.
// Extra lines grow the target and face together.
func (fonts Typefaces) TouchAction(c *ui.Context, text string, icon *ui.SVG, primary, disabled bool) ui.Element {
	b := Control(c).Label(text).Radius(9).Center().MinHeight(48).MinWidth(48).Shrink(1).Padding(13, 9).Disabled(disabled).DimDisabled(false)
	b.Children(func() {
		fg := ActionFace(c, b, primary, disabled, 10, 6)
		if icon != nil {
			b.Gap(5)
			PressIcon(c, b, icon).TextColor(fg)
		}
		ui.Text(c, text).LetterSpacing(fonts.Spacing(text)).FontWeight(500).FontSize(LabelSize(c, 13.5)).TextAlign(ui.Center).Shrink(1).TextColor(fg)
	})
	return b
}

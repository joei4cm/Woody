package assets

import (
	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// Landing uses the active scene as the surface, keeping text on the quiet
// side of the horizon. No independent timer for the brand or quick actions.
func Landing(c *ui.Context, scene, brand, headline string, mark func(*ui.Context, float32), width, height float32, active, joined bool) {
	t := c.Theme()
	small := width < 520
	padding, heading, seal := float32(30), float32(29), float32(28)
	if small {
		padding, heading, seal = 19, 22, 24
	}
	cover := Enter(c, ui.Column(c))
	if !joined {
		cover.Radius(17).Clip()
	}
	cover.Children(func() {
		PanoramaActive(c, ui.Column(c).MinHeight(height).Justify(ui.Center).Padding(13, padding).Gap(6), scene, active).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				BrandSeal(c, seal, mark)
				ui.Text(c, brand).FontSize(15).FontWeight(600).TextColor(t.Accent).SingleLine().Shrink(1)
			})
			ui.Text(c, headline).FontSize(LabelSize(c, heading)).LineHeight(1.18).FontWeight(600).MaxWidthPercent(73)
		})
	})
}

var starts = []struct {
	title string
	icon  *ui.SVG
	color ui.Color
}{
	{"安排今天的优先级", Icon("plan"), ui.Hex("#167d72")},
	{"整理会议笔记", Icon("compose-note"), ui.Hex("#3966bb")},
	{"拆解项目需求", Icon("flow"), ui.Hex("#8750bf")},
}
var insertArrow = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M6 18 18 6M7 6h11v11"/></svg>`))

// Starters only insert editable text. Sending still belongs to the composer.
func Starters(c *ui.Context, width float32, touch bool) string {
	t := c.Theme()
	var pick string
	vertical := width < 560
	list := ui.Row(c).Gap(10)
	if vertical {
		list.Column().AlignItems(ui.Stretch).Gap(1).Radius(14).Padding(3, 0).Background(t.Surface).Border(1, t.Border)
	}
	list.Children(func() {
		for i, s := range starts {
			if vertical && i > 0 {
				ui.Box(c).Height(1).MarginX(12).Background(t.Border)
			}
			label := locale.T(c, s.title)
			tone := s.color
			if t.Dark {
				tone = tone.Mix(t.Text, .44)
			}
			if c.Preferences().HighContrast {
				tone = t.Text
			}
			b := Control(c).Label(label).Tooltip(label).AlignItems(ui.Center).Gap(9).Radius(10).Padding(0, 12).Height(39)
			if !vertical {
				b.Basis(0).Grow(1)
			}
			if touch {
				b.Height(50)
			}
			hot := b.Hovered() || b.FocusWithin()
			if hot || b.Pressed() {
				b.Background(t.SurfacePressed)
			} else if !vertical {
				b.Background(t.Surface.Mix(t.TextMuted, .045))
			}
			b.Children(func() {
				ui.Box(c).Size(24, 24).Center().Radius(7).Background(tone.Alpha(.095)).Children(func() { PressIcon(c, b, s.icon).TextColor(tone) })
				ui.Text(c, label).Grow(1).Basis(0).SingleLine().FontSize(LabelSize(c, 13)).FontWeight(500)
				arrow := Inline(c, insertArrow).TextColor(t.TextMuted)
				if !c.Preferences().ReduceMotion && c.WindowActive() {
					n := float32(0)
					if hot {
						n = 1.5
					}
					shift := b.Animate("lift-arrow", n, FeedbackTime)
					arrow.Translate(shift, -shift)
				}
			})
			if b.Clicked() {
				pick = label
			}
		}
	})
	return pick
}

// Keep the hit box stationary. Only the active glyph lifts into place.
func TabInk(c *ui.Context, b ui.Element, active bool, icon *ui.SVG, fg ui.Color) {
	glyph := PressIcon(c, b, icon).TextColor(fg)
	if c.Preferences().ReduceMotion || !c.WindowActive() {
		return
	}
	up := float32(0)
	if active {
		up = 1
	}
	n := b.Animate("active-tab", up, ChangeTime)
	glyph.Translate(0, -n).TransformOrigin(.5, .5).Scale(1+.055*n, 1+.055*n)
}

// StudioLink keeps a short visual label and a full touch target on Bullseye.
func StudioLink(c *ui.Context, icon *ui.SVG, name string, touch bool) bool {
	t := c.Theme()
	label := locale.T(c, name)
	h := float32(32)
	if touch {
		h = 48
	}
	b := Control(c).Label(label).Tooltip(label).Shrink(1).MinWidth(48).Radius(8).Height(h).Padding(0, 9).Gap(6).Center()
	if b.Hovered() || b.FocusWithin() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		PressIcon(c, b, icon).TextColor(t.Accent)
		ui.Text(c, label).SingleLine().Shrink(1).FontSize(13).FontWeight(500).TextColor(t.TextMuted)
	})
	return b.Clicked()
}

package app

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDuotoneIconsRenderBothSchemes rasterizes each duotone SVG the pack
// ships in both color schemes. Duotone means at least two distinct visible
// colors, and the schemes must differ — the icon sheet screenshots show the
// same thing through ui.Image; this shows it at the SVG's own rasterizer.
func TestDuotoneIconsRenderBothSchemes(t *testing.T) {
	for name, svg := range map[string]*ui.SVG{
		"agent-local-duotone":      agentLocalColor,
		"agent-woody-duotone":      agentWoodyColor,
		"status-protected-duotone": protectedColor,
		"status-conflict-duotone":  conflictColorIcon,
		"handoff-duotone":          handoffColor,
	} {
		light := svg.WithDark(false).Image(32, 32, nil)
		dark := svg.WithDark(true).Image(32, 32, nil)
		if light == nil || dark == nil {
			t.Fatalf("%s: the raster failed", name)
		}
		lc := visibleColors(light)
		dc := visibleColors(dark)
		if len(lc) < 2 {
			t.Fatalf("%s: the light scheme shows %d visible colors, want the duotone's two", name, len(lc))
		}
		if len(dc) < 2 {
			t.Fatalf("%s: the dark scheme shows %d visible colors, want the duotone's two", name, len(dc))
		}
		if sameColorSet(lc, dc) {
			t.Fatalf("%s: light and dark rasters draw the same colors; the scheme did not switch", name)
		}
	}
}

// visibleColors collects the opaque and translucent shades a raster draws.
func visibleColors(img *image.RGBA) map[color.RGBA]int {
	out := map[color.RGBA]int{}
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); c.A > 0 {
				// Quantize, so antialiasing's many blends do not drown
				// the fills the icon actually specifies.
				out[quantize(c)]++
			}
		}
	}
	return out
}

func quantize(c color.RGBA) color.RGBA {
	const step = 32
	return color.RGBA{
		R: uint8(int(c.R)/step) * step,
		G: uint8(int(c.G)/step) * step,
		B: uint8(int(c.B)/step) * step,
		A: c.A,
	}
}

func sameColorSet(a, b map[color.RGBA]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

package app

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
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

func TestIconInventory(t *testing.T) {
	var m struct {
		Icons []struct{ Name, File, Mode string }
	}
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("assets/svg/*/*.svg")
	if len(files) != len(m.Icons) || len(files) == 0 {
		t.Fatalf("%d files, %d entries", len(files), len(m.Icons))
	}
	seen := map[string]bool{}
	for _, icon := range m.Icons {
		if seen[icon.Name] || seen[icon.File] {
			t.Errorf("Duplicate icon %s", icon.Name)
		}
		seen[icon.Name], seen[icon.File] = true, true
		raw, err := os.ReadFile("assets/" + icon.File)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("href=")) || icon.Mode == "mono" && !bytes.Contains(raw, []byte("currentColor")) {
			t.Errorf("Check embedded icon %s", icon.Name)
		}
		if icon.Mode == "mono" {
			var root struct {
				ViewBox string `xml:"viewBox,attr"`
				Stroke  string `xml:"stroke-width,attr"`
				Cap     string `xml:"stroke-linecap,attr"`
				Join    string `xml:"stroke-linejoin,attr"`
			}
			if xml.Unmarshal(raw, &root) != nil || root.ViewBox != "0 0 24 24" || root.Stroke != "1.75" || root.Cap != "round" || root.Join != "round" {
				t.Errorf("inconsistent geometry for %s: %+v", icon.Name, root)
			}
		}
		svg := ui.MustParseSVG(raw)
		for _, dark := range []bool{false, true} {
			img := svg.WithDark(dark).Image(24, 24, nil)
			var ink image.Rectangle
			for y := 0; y < 24; y++ {
				for x := 0; x < 24; x++ {
					if img.RGBAAt(x, y).A > 32 {
						ink = ink.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			// Allow 1.5 dp of optical offset for asymmetric strokes.
			if ink.Empty() || math.Abs(float64(ink.Min.X+ink.Max.X-24)) > 3 || math.Abs(float64(ink.Min.Y+ink.Max.Y-24)) > 3 {
				t.Errorf("%s dark=%t ink=%v", icon.Name, dark, ink)
			}
		}
	}
}

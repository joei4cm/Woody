package assets

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// Brand marks (v5.2): theme-bound light/dark, zero filter/animation.
//
//go:embed brand/woody-mark-light.svg
var svgBrandLight []byte

//go:embed brand/woody-mark-dark.svg
var svgBrandDark []byte

var (
	brandMarkLight = ui.MustParseSVG(svgBrandLight)
	brandMarkDark  = ui.MustParseSVG(svgBrandDark)
)

//go:embed svg/mono/*.svg
var symbols embed.FS

var Language = Icon("language")

func Icon(name string) *ui.SVG {
	data, err := symbols.ReadFile("svg/mono/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}

// BrandMark draws the Woody top-bar mark bound to the current theme.
func BrandMark(c *ui.Context, size float32) {
	svg := brandMarkLight
	if c.Theme().Dark {
		svg = brandMarkDark
	}
	ui.Image(c, svg).Size(size, size)
}

//go:embed brand/icon.png
var TrayIcon []byte

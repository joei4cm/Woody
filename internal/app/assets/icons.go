package assets

import (
	"embed"

	"github.com/egoist/mygo/ui"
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

//go:embed brand/bullseye-compact.svg
var bullseyeSVG []byte

var (
	bullseyeLight = ui.MustParseSVG(bullseyeSVG)
	bullseyeDark  = bullseyeLight.WithDark(true)
)

// BullseyeMark draws the paired client's mark against the active theme.
func BullseyeMark(c *ui.Context, size float32) {
	svg := bullseyeLight
	if c.Theme().Dark {
		svg = bullseyeDark
	}
	ui.Image(c, svg).Size(size, size)
}

//go:embed brand/icon.png
var TrayIcon []byte

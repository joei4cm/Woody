package assets

import (
	"hash/fnv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Separate shape and color to keep members recognizable without relying
// on color alone. An explicit avatar selection always takes precedence.
var marks = func() []*ui.SVG {
	var result []*ui.SVG
	for _, path := range []string{
		"M12 2 2 7l10 5 10-5zM2 12l10 5 10-5M2 17l10 5 10-5",
		"M8 6 2 12l6 6M16 6l6 6-6 6M14 3l-4 18",
		"M12 2 3 7v10l9 5 9-5V7zM3 7l9 5 9-5M12 12v10M7.5 4.5l9 5",
		"M3 12Q11 11 12 2q1 9 9 10-8 1-9 10-1-9-9-10ZM19 2v4m-2-2h4",
		"M3 6l6 6-6 6M12 18h9",
		"M12 21C6 21 2 16 2 10l10 5 10-5c0 6-4 11-10 11Zm0-6V3L7 8m5-5 5 5",
	} {
		result = append(result, ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="`+path+`"/></svg>`)))
	}
	return result
}()

func identity(seed string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(strings.TrimPrefix(seed, "provider:")))
	return h.Sum32()
}

func Tint(c *ui.Context, seed string) ui.Color {
	colors := [...]string{"#5a59c4", "#2577be", "#137f74", "#b45b35", "#9550ad"}
	color := ui.Hex(colors[(identity(seed)>>16)%uint32(len(colors))])
	if c.Theme().Dark {
		color = color.Mix(c.Theme().Text, .46)
	}
	return color
}

func MemberMark(c *ui.Context, seed string, size float32) {
	color := Tint(c, seed)
	icon := marks[(identity(seed)>>8)%uint32(len(marks))]
	ui.Box(c).Size(size, size).Radius(size * .31).Center().Background(color.Alpha(.13)).Children(func() {
		ui.Icon(c, icon).Size(size*.68, size*.68).TextColor(color)
	})
}

package assets

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// Static weights work with the native and headless text engines alike.
// See fonts/README.md for coverage, upstream sources and licenses.
//
//go:embed fonts/*.ttf
var fonts embed.FS

func init() {
	for _, face := range []struct{ file, family string }{
		{"geist-400", "Geist"}, {"geist-600", "Geist"},
		{"woody-sc-400", "Woody Sans SC"}, {"woody-sc-500", "Woody Sans SC"},
		{"geist-latin-ext-400", "Geist Latin Ext"}, {"geist-vietnamese-400", "Geist Vietnamese"},
		{"geist-cyrillic-400", "Geist Cyrillic"},
		{"woody-tc-400", "Woody Sans TC"}, {"woody-jp-400", "Woody Sans JP"},
		{"woody-kr-400", "Woody Sans KR"}, {"woody-arabic-400", "Woody Sans Arabic"},
		{"geist-mono-400", "Geist Mono"},
	} {
		data, err := fonts.ReadFile("fonts/" + face.file + ".ttf")
		if err != nil {
			panic(err)
		}
		if err := ui.RegisterFont(data, face.family); err != nil {
			panic(face.file + ": " + err.Error())
		}
	}
}

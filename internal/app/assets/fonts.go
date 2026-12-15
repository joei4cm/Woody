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
		{"lato-400", "Lato"}, {"lato-500", "Lato"}, {"lato-600", "Lato"},
		{"inter-400", "Inter"}, {"inter-500", "Inter"}, {"inter-600", "Inter"},
		{"noto-sc-400", "Woody Noto SC"}, {"noto-sc-500", "Woody Noto SC"},
		{"woody-kr-400", "Woody Sans KR"}, {"woody-arabic-400", "Woody Sans Arabic"},
		{"ibm-plex-mono-400", "IBM Plex Mono"},
		{"jetbrains-mono-400", "JetBrains Mono"},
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

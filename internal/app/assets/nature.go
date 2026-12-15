package assets

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed landscape.svg ocean.svg dunes.svg stars.svg
var scenes embed.FS

func illustration(name string) *ui.SVG {
	b, err := scenes.ReadFile(name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(b)
}

type Scene struct {
	ID, Name    string
	Art         *ui.SVG
	light, dark colors
}

type colors struct {
	accent, hover, ink, muted, secondary                      string
	chrome, canvas, elevated, subtle, selected, line, control string
}

// Keep warning, error, success and diff colors semantic across Scenes.
var Scenes = []Scene{
	{"forest", "山林", illustration("landscape"),
		colors{"#11755e", "#095942", "#162f2b", "#405e55", "#58716a", "#f4f8f6", "#ffffff", "#ffffff", "#eaf3ef", "#d7efe6", "#dce6e2", "#9ab7ad"},
		colors{"#65ddbc", "#90efd1", "#e6f5f0", "#aecac3", "#96b5ae", "#101d1d", "#162625", "#1d3130", "#223836", "#204e45", "#2e4846", "#547672"}},
	{"ocean", "大海", illustration("ocean"),
		colors{"#1765b5", "#10529c", "#152e4d", "#425d7b", "#596e88", "#f2f7fc", "#ffffff", "#ffffff", "#e9f2fc", "#d9eeff", "#dce5ef", "#a2b7d0"},
		colors{"#7fc5ff", "#a6d7ff", "#edf5ff", "#bdcfe9", "#9eafc9", "#0d1726", "#121f32", "#1a2b41", "#20344d", "#1b4369", "#2a4059", "#567899"}},
	{"dunes", "沙丘", illustration("dunes"),
		colors{"#ae4f28", "#843315", "#392b26", "#694e41", "#7d6558", "#fbf6f1", "#fffefd", "#ffffff", "#f8ede3", "#ffe5cb", "#ebddd2", "#c39f88"},
		colors{"#ffac78", "#ffc998", "#fff1e8", "#dfc1ae", "#c2a696", "#231a18", "#2c211e", "#382b25", "#46322b", "#5a3829", "#513b32", "#956c54"}},
	{"stars", "星夜", illustration("stars"),
		colors{"#6852bb", "#4b389c", "#262341", "#574f76", "#6e658c", "#f6f5fc", "#ffffff", "#ffffff", "#efedfb", "#e6e2ff", "#e2dff1", "#afa6ca"},
		colors{"#b9a8ff", "#d2c7ff", "#f2eeff", "#d2cbe9", "#b0a8ce", "#151627", "#1e1e33", "#282740", "#302f4b", "#40376b", "#3b3959", "#7268a1"}},
}

func (s Scene) palette(dark bool) colors {
	if dark {
		return s.dark
	}
	return s.light
}

func (s Scene) Tokens(dark bool) Tokens {
	t := Design.Themes.Light
	if dark {
		t = Design.Themes.Dark
	}
	v := s.palette(dark)
	t.Surface.Chrome, t.Surface.Canvas, t.Surface.Elevated = v.chrome, v.canvas, v.elevated
	t.Surface.Hover, t.Surface.Subtle, t.Surface.Active = v.subtle, v.subtle, v.selected
	t.Text.Primary, t.Text.Description, t.Text.Secondary = v.ink, v.muted, v.muted
	t.Text.Tertiary, t.Text.Placeholder = v.secondary, v.secondary
	t.Border.Default, t.Border.Subtle, t.Border.Control, t.Border.Strong = v.line, v.line, v.control, v.control
	t.Action.PrimaryBg, t.Action.BrandBg, t.Action.PrimaryHover = v.accent, v.accent, v.hover
	if dark {
		t.Action.PrimaryText, t.Action.BrandText, t.Text.Inverse = v.chrome, v.chrome, v.chrome
	}
	t.Focus.RingColor = v.accent
	return t
}

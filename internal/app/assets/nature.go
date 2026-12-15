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
		colors{"#11755e", "#095942", "#202725", "#54605c", "#65736e", "#f7f8f8", "#ffffff", "#ffffff", "#f0f4f2", "#e3efea", "#e2e7e5", "#bdc9c4"},
		colors{"#65ddbc", "#90efd1", "#e6f5f0", "#aecac3", "#96b5ae", "#141a19", "#19201e", "#1d3130", "#25302d", "#204e45", "#2e4846", "#547672"}},
	{"ocean", "大海", illustration("ocean"),
		colors{"#1765b5", "#10529c", "#1d2530", "#525f71", "#657185", "#f7f8fa", "#ffffff", "#ffffff", "#eff3f8", "#e3edfb", "#e2e7ed", "#bcc7d5"},
		colors{"#7fc5ff", "#a6d7ff", "#edf5ff", "#bdcfe9", "#9eafc9", "#14181e", "#191e25", "#1a2b41", "#242d37", "#1b4369", "#2a4059", "#567899"}},
	{"dunes", "沙丘", illustration("dunes"),
		colors{"#ae4f28", "#843315", "#302923", "#68594e", "#75695e", "#f9f8f6", "#fffefd", "#ffffff", "#f5f1ec", "#f8e9dc", "#e9e3de", "#d0c1b7"},
		colors{"#ffac78", "#ffc998", "#fff1e8", "#dfc1ae", "#c2a696", "#1b1816", "#211e1c", "#2e2825", "#46322b", "#5a3829", "#513b32", "#956c54"}},
	{"stars", "星夜", illustration("stars"),
		colors{"#6852bb", "#4b389c", "#262531", "#5c586e", "#726e81", "#f8f8fb", "#ffffff", "#ffffff", "#f1f0f8", "#eae6fb", "#e6e4ef", "#c5c1d8"},
		colors{"#b9a8ff", "#d2c7ff", "#f2eeff", "#d2cbe9", "#b0a8ce", "#16161d", "#1b1b23", "#22222e", "#292935", "#38344e", "#343440", "#7268a1"}},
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

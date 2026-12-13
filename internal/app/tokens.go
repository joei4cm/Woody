package app

import (
	_ "embed"
	"encoding/json"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/tokens-v5.json
var tokensJSON []byte

// fontUI prefers Inter and falls back to the system sans and the embedded
// CJK face. fontMono prefers JetBrains Mono and falls back to the system
// monospace. Neither family is installed on this machine.
const (
	fontUI   = "Inter, system-ui, Noto Sans CJK SC"
	fontMono = "JetBrains Mono, Liberation Mono, DejaVu Sans Mono, monospace"
)

// tokens is the design source. assets/tokens.json is the only place the
// numbers live; the theme below is derived from it.
type tokens struct {
	Brand struct {
		AccentLight string `json:"accentLight"`
		AccentDark  string `json:"accentDark"`
	} `json:"brand"`
	Themes struct {
		Light                 themeTokens `json:"light"`
		Dark                  themeTokens `json:"dark"`
		HighContrastOverrides struct {
			Light contrastTokens `json:"light"`
			Dark  contrastTokens `json:"dark"`
		} `json:"highContrastOverrides"`
	} `json:"themes"`
	Density struct {
		Presets map[string]struct {
			Spacing int `json:"mygoSpacingUnit"`
		} `json:"presets"`
	} `json:"density"`
	Radius struct {
		Sm int `json:"sm"`
	} `json:"radius"`
}

type themeTokens struct {
	Surface struct {
		Chrome, Canvas, Subtle, Elevated, Hover, Active string
	} `json:"surface"`
	Text struct {
		Primary, Description, Secondary, Tertiary, Placeholder, Inverse string
	} `json:"text"`
	Border struct {
		Subtle, Default, Control, Strong string
	} `json:"border"`
	Action struct {
		PrimaryBg, PrimaryHover, PrimaryText string
		BrandBg, BrandText                   string
	} `json:"action"`
	Focus struct {
		RingColor  string `json:"ringColor"`
		RingWidth  int    `json:"ringWidth"`
		RingOffset int    `json:"ringOffset"`
	} `json:"focus"`
	Semantic struct {
		SuccessText, SuccessBg, SuccessBorder string
		WarningText, WarningBg, WarningBorder string
		DangerText, DangerBg, DangerBorder    string
		DiffAddBg, DiffAddGutter              string
		DiffDelBg, DiffDelGutter              string
		InfoText, InfoBg                      string
		VlmText, VlmBg                        string
		OmniText, OmniBg                      string
		ImgText, ImgBg                        string
		VidText, VidBg                        string
	} `json:"semantic"`
}

type contrastTokens struct {
	BorderDefault  string `json:"borderDefault"`
	TextSecondary  string `json:"textSecondary"`
	FocusRingColor string `json:"focusRingColor"`
	FocusRingWidth int    `json:"focusRingWidth"`
}

type v5File struct {
	Semantic struct {
		Light v5Sem `json:"light"`
		Dark  v5Sem `json:"dark"`
	} `json:"semantic"`
	Layout struct {
		DensitySpacing map[string]int `json:"densitySpacing"`
		Radii          struct {
			Button int `json:"button"`
		} `json:"concentricRadii"`
	} `json:"layout"`
}

type v5Sem struct {
	BgBase, BgSurface, BgElevated, BgHover, BgSelected, BgChip            string
	BorderDefault, BorderInput, BorderStrong                              string
	InkPrimary, InkDescription, InkSecondary, InkTertiary, InkPlaceholder string
	AccentSolid, AccentOnSolid, CtaNeutral, CtaOnNeutral, FocusRing       string
	OkBg, OkText, WarnBg, WarnText, ErrBg, ErrText                        string
	VlmBg, VlmText, OmniBg, OmniText, ImgBg, ImgText, VidBg, VidText      string
	DiffAddBg, DiffAddText, DiffDelBg, DiffDelText                        string
}

func loadTokens() tokens {
	var raw v5File
	if err := json.Unmarshal(tokensJSON, &raw); err != nil {
		panic("tokens-v5.json: " + err.Error())
	}
	t := tokens{}
	t.Brand.AccentLight = raw.Semantic.Light.AccentSolid
	t.Brand.AccentDark = raw.Semantic.Dark.AccentSolid
	t.Themes.Light = raw.Semantic.Light.theme()
	t.Themes.Dark = raw.Semantic.Dark.theme()
	t.Themes.HighContrastOverrides.Light = contrastTokens{
		BorderDefault: raw.Semantic.Light.InkSecondary, TextSecondary: raw.Semantic.Light.InkDescription,
		FocusRingColor: raw.Semantic.Light.FocusRing, FocusRingWidth: 3,
	}
	t.Themes.HighContrastOverrides.Dark = contrastTokens{
		BorderDefault: raw.Semantic.Dark.InkSecondary, TextSecondary: raw.Semantic.Dark.InkPrimary,
		FocusRingColor: raw.Semantic.Dark.FocusRing, FocusRingWidth: 3,
	}
	t.Density.Presets = map[string]struct {
		Spacing int `json:"mygoSpacingUnit"`
	}{}
	for name, n := range raw.Layout.DensitySpacing {
		t.Density.Presets[name] = struct {
			Spacing int `json:"mygoSpacingUnit"`
		}{Spacing: n}
	}
	radius := raw.Layout.Radii.Button
	if radius == 0 {
		radius = 8
	}
	t.Radius.Sm = radius
	return t
}

func (s v5Sem) theme() themeTokens {
	var out themeTokens
	out.Surface.Chrome = s.BgBase
	out.Surface.Canvas = s.BgSurface
	out.Surface.Subtle = s.BgChip
	out.Surface.Elevated = s.BgElevated
	out.Surface.Hover = s.BgHover
	out.Surface.Active = s.BgSelected
	out.Text.Primary = s.InkPrimary
	out.Text.Description = s.InkDescription
	out.Text.Secondary = s.InkSecondary
	out.Text.Tertiary = s.InkTertiary
	out.Text.Placeholder = s.InkPlaceholder
	out.Text.Inverse = s.CtaOnNeutral
	out.Border.Subtle = s.BorderDefault
	out.Border.Default = s.BorderDefault
	out.Border.Control = s.BorderInput
	out.Border.Strong = s.BorderStrong
	out.Action.PrimaryBg = s.CtaNeutral
	out.Action.PrimaryHover = s.InkDescription
	out.Action.PrimaryText = s.CtaOnNeutral
	out.Action.BrandBg = s.AccentSolid
	out.Action.BrandText = s.AccentOnSolid
	out.Focus.RingColor = s.FocusRing
	out.Focus.RingWidth = 2
	out.Focus.RingOffset = 2
	out.Semantic.SuccessText = s.OkText
	out.Semantic.SuccessBg = s.OkBg
	out.Semantic.SuccessBorder = s.OkText
	out.Semantic.WarningText = s.WarnText
	out.Semantic.WarningBg = s.WarnBg
	out.Semantic.WarningBorder = s.WarnText
	out.Semantic.DangerText = s.ErrText
	out.Semantic.DangerBg = s.ErrBg
	out.Semantic.DangerBorder = s.ErrText
	out.Semantic.DiffAddBg = s.DiffAddBg
	out.Semantic.DiffAddGutter = s.DiffAddBg
	out.Semantic.DiffDelBg = s.DiffDelBg
	out.Semantic.DiffDelGutter = s.DiffDelBg
	out.Semantic.InfoText = s.VlmText
	out.Semantic.InfoBg = s.VlmBg
	out.Semantic.VlmText, out.Semantic.VlmBg = s.VlmText, s.VlmBg
	out.Semantic.OmniText, out.Semantic.OmniBg = s.OmniText, s.OmniBg
	out.Semantic.ImgText, out.Semantic.ImgBg = s.ImgText, s.ImgBg
	out.Semantic.VidText, out.Semantic.VidBg = s.VidText, s.VidBg
	return out
}

var design = loadTokens()

// density is the Spacing preset. Standard is the default.
type density int

const (
	densityCompact density = iota
	densityStandard
	densityComfortable
)

func (d density) spacing() float32 {
	name := "standard"
	switch d {
	case densityCompact:
		name = "compact"
	case densityComfortable:
		name = "comfortable"
	}
	if p, ok := design.Density.Presets[name]; ok && p.Spacing > 0 {
		return float32(p.Spacing)
	}
	return 4
}

func (d density) label() string {
	switch d {
	case densityCompact:
		return "紧凑"
	case densityComfortable:
		return "宽舒"
	default:
		return "标准"
	}
}

const columnPadX float32 = 16

const (
	diffLineNumWidth float32 = 44
	diffSignWidth    float32 = 20
	diffCodePad      float32 = 12
)

func (d density) headerHeight() float32 {
	switch d {
	case densityCompact:
		return 38
	case densityComfortable:
		return 44
	}
	return 40
}
func (d density) headerControlHeight() float32 {
	switch d {
	case densityCompact:
		return 26
	case densityComfortable:
		return 32
	}
	return 28
}
func (d density) subHeaderHeight() float32 {
	switch d {
	case densityCompact:
		return 34
	case densityComfortable:
		return 40
	}
	return 36
}
func (d density) footerHeight() float32 {
	switch d {
	case densityCompact:
		return 44
	case densityComfortable:
		return 52
	}
	return 48
}
func (d density) controlHeight() float32 {
	switch d {
	case densityCompact:
		return 28
	case densityComfortable:
		return 36
	}
	return 32
}

// frameFor is the v4 window rule: 960–1119, 1120–1399, and 1400 and wider.
func frameFor(width float32) (left, dm, providerRatio float32) {
	switch {
	case width >= 1400:
		return 244, 396, 0.44
	case width >= 1120:
		return 244, 356, 0.45
	default:
		return 212, 312, 0.44
	}
}

// paint is the slice of the token set the layout paints itself with.
type paint struct {
	chrome, canvas, elevated, subtle, hover, active ui.Color
	track, thumb                                    ui.Color
	ink, inkDesc, ink2, ink3, placeholder, inverse  ui.Color
	line, control, lineStrong                       ui.Color
	primaryBg, primaryHover, onPrimary              ui.Color
	brand, onBrand                                  ui.Color
	greenDot, amberDot, redDot                      ui.Color
	focus                                           ui.Color
	green, greenBg, greenEdge                       ui.Color
	amber, amberBg, amberEdge                       ui.Color
	red, redBg, redEdge                             ui.Color
	info, infoBg                                    ui.Color
	vlm, vlmBg, omni, omniBg                        ui.Color
	img, imgBg, vid, vidBg                          ui.Color
	addBg, addGutter                                ui.Color
	delBg, delGutter                                ui.Color
	avatarEdge                                      ui.Color
	radius                                          float32
	spacing                                         float32
}

// themeFor derives the window theme from the tokens, the appearance and the
// chosen density. Accent, spacing, radius and the focus ring all go through
// the theme API. WithPreferences keeps the desktop's contrast and text scale.
func themeFor(dark bool, prefs ui.Preferences, d density) *ui.Theme {
	src := design.Themes.Light
	accent := ui.Hex(design.Brand.AccentLight)
	base := ui.LightTheme()
	if dark {
		src = design.Themes.Dark
		accent = ui.Hex(design.Brand.AccentDark)
		base = ui.DarkTheme()
	}
	t := base.WithPreferences(prefs)
	t = t.WithAccent(accent)
	t.Spacing = d.spacing()
	t.Radius = float32(design.Radius.Sm)
	t.Background = ui.Hex(src.Surface.Chrome)
	t.Surface = ui.Hex(src.Surface.Canvas)
	t.SurfaceHover = ui.Hex(src.Surface.Hover)
	t.SurfacePressed = ui.Hex(src.Surface.Active)
	t.Border = ui.Hex(src.Border.Default)
	t.Text = ui.Hex(src.Text.Primary)
	t.TextMuted = ui.Hex(src.Text.Secondary)
	t.Focus = ui.Hex(src.Focus.RingColor)
	t.FocusRingWidth = float32(src.Focus.RingWidth)
	t.FocusRingOffset = float32(src.Focus.RingOffset)
	// CJK falls back to a sans face registered with the app, listed after
	// the interface font so Latin stays the desktop's own and the marks
	// sit on the line instead of in a serif fallback's gap.
	t.Font = fontUI
	t.Success = ui.Hex(src.Semantic.SuccessText)
	t.Warning = ui.Hex(src.Semantic.WarningText)
	t.Danger = ui.Hex(src.Semantic.DangerText)
	t.Selection = ui.Hex(src.Semantic.InfoBg)
	t.Inverse = ui.Hex(src.Text.Primary)
	t.InverseText = ui.Hex(src.Text.Inverse)
	if prefs.HighContrast {
		over := design.Themes.HighContrastOverrides.Light
		if dark {
			over = design.Themes.HighContrastOverrides.Dark
		}
		t.Border = ui.Hex(over.BorderDefault)
		t.TextMuted = ui.Hex(over.TextSecondary)
		t.Focus = ui.Hex(over.FocusRingColor)
		t.FocusRingWidth = float32(over.FocusRingWidth)
	}
	// Primary buttons stay ink, not the brand accent: the accent is reserved
	// for Woody's own marks. Inactive windows keep the same accent.
	t.Accent = ui.Hex(src.Action.PrimaryBg)
	t.AccentHover = ui.Hex(src.Action.PrimaryHover)
	t.AccentPressed = ui.Hex(src.Action.PrimaryHover)
	t.AccentText = ui.Hex(src.Action.PrimaryText)
	t.InactiveAccent = t.Accent
	return t
}

func paints(c *ui.Context, d density) paint {
	dark := c.Theme().Dark
	src := design.Themes.Light
	if dark {
		src = design.Themes.Dark
	}
	p := paint{
		chrome: ui.Hex(src.Surface.Chrome), canvas: ui.Hex(src.Surface.Canvas),
		elevated: ui.Hex(src.Surface.Elevated), subtle: ui.Hex(src.Surface.Subtle),
		hover: ui.Hex(src.Surface.Hover), active: ui.Hex(src.Surface.Active),
		ink: ui.Hex(src.Text.Primary), inkDesc: ui.Hex(src.Text.Description),
		ink2: ui.Hex(src.Text.Secondary), ink3: ui.Hex(src.Text.Tertiary),
		placeholder: ui.Hex(src.Text.Placeholder), inverse: ui.Hex(src.Text.Inverse),
		line: ui.Hex(src.Border.Default), control: ui.Hex(src.Border.Control),
		lineStrong:   ui.Hex(src.Border.Strong),
		track:        trackColor(dark),
		thumb:        thumbColor(dark),
		primaryBg:    ui.Hex(src.Action.PrimaryBg),
		primaryHover: ui.Hex(src.Action.PrimaryHover),
		onPrimary:    ui.Hex(src.Action.PrimaryText),
		brand:        ui.Hex(src.Action.BrandBg),
		onBrand:      ui.Hex(src.Action.BrandText),
		greenDot:     dotColor(dark, "#16A34A", "#22C55E"),
		amberDot:     dotColor(dark, "#D97706", "#F59E0B"),
		avatarEdge:   avatarEdgeColor(dark),
		redDot:       dotColor(dark, "#DC2626", "#EF4444"),
		focus:        ui.Hex(src.Focus.RingColor),
		green:        ui.Hex(src.Semantic.SuccessText),
		greenBg:      ui.Hex(src.Semantic.SuccessBg),
		greenEdge:    ui.Hex(src.Semantic.SuccessBorder),
		amber:        ui.Hex(src.Semantic.WarningText),
		amberBg:      ui.Hex(src.Semantic.WarningBg),
		amberEdge:    ui.Hex(src.Semantic.WarningBorder),
		red:          ui.Hex(src.Semantic.DangerText),
		redBg:        ui.Hex(src.Semantic.DangerBg),
		redEdge:      ui.Hex(src.Semantic.DangerBorder),
		info:         ui.Hex(src.Semantic.InfoText),
		infoBg:       ui.Hex(src.Semantic.InfoBg),
		vlm:          ui.Hex(src.Semantic.VlmText),
		vlmBg:        ui.Hex(src.Semantic.VlmBg),
		omni:         ui.Hex(src.Semantic.OmniText),
		omniBg:       ui.Hex(src.Semantic.OmniBg),
		img:          ui.Hex(src.Semantic.ImgText),
		imgBg:        ui.Hex(src.Semantic.ImgBg),
		vid:          ui.Hex(src.Semantic.VidText),
		vidBg:        ui.Hex(src.Semantic.VidBg),
		addBg:        ui.Hex(src.Semantic.DiffAddBg),
		addGutter:    ui.Hex(src.Semantic.DiffAddGutter),
		delBg:        ui.Hex(src.Semantic.DiffDelBg),
		delGutter:    ui.Hex(src.Semantic.DiffDelGutter),
		radius:       float32(design.Radius.Sm),
		spacing:      d.spacing(),
	}
	if c.Preferences().HighContrast {
		over := design.Themes.HighContrastOverrides.Light
		if dark {
			over = design.Themes.HighContrastOverrides.Dark
		}
		p.line = ui.Hex(over.BorderDefault)
		p.ink2 = ui.Hex(over.TextSecondary)
		p.focus = ui.Hex(over.FocusRingColor)
	}
	return p
}

func translucentBorder(dark, control bool) ui.Color {
	a := float32(0.08)
	if control {
		a = 0.13
	}
	if dark {
		return ui.RGBA(255, 255, 255, a)
	}
	return ui.RGBA(24, 24, 27, a)
}

func trackColor(dark bool) ui.Color {
	if dark {
		return ui.Hex("#1B1B1F")
	}
	return ui.Hex("#E8E7E3")
}

func thumbColor(dark bool) ui.Color {
	if dark {
		return ui.Hex("#2C2C32")
	}
	return ui.Hex("#FFFFFF")
}

func onBrand(dark bool) ui.Color {
	if dark {
		return ui.Hex("#18181B")
	}
	return ui.Hex("#FFFFFF")
}

func dotColor(dark bool, light, night string) ui.Color {
	if dark {
		return ui.Hex(night)
	}
	return ui.Hex(light)
}

// avatarEdgeColor is the neutral hairline every avatar container gets, so
// light artwork keeps an edge on the dark canvas and dark artwork on the
// light one (Peter's light-canvas audit, item P2-7).
func avatarEdgeColor(dark bool) ui.Color {
	if dark {
		return ui.RGBA(255, 255, 255, 0.12)
	}
	return ui.RGBA(0, 0, 0, 0.10)
}

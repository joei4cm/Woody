package app

import (
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
)

var design = assets.Design

type themeTokens = assets.Tokens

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
		return 40
	case densityComfortable:
		return 52
	}
	return 44
}
func (d density) subHeaderHeight() float32 {
	switch d {
	case densityCompact:
		return 34
	case densityComfortable:
		return 44
	}
	return 38
}
func (d density) footerHeight() float32 {
	switch d {
	case densityCompact:
		return 36
	case densityComfortable:
		return 48
	}
	return 42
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

// Reserve most of the width for the conversation or the active diff.
func frameFor(width float32) (left, dm, providerRatio float32) {
	switch {
	case width >= 1400:
		return 222, 350, 0.44
	case width >= 1120:
		return 212, 324, 0.45
	default:
		return 198, 288, 0.44
	}
}

// paint is the slice of the token set the layout paints itself with.
type paint struct {
	fonts                                           assets.Typefaces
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

func themeFor(src themeTokens, dark bool, prefs ui.Preferences, d density) *ui.Theme {
	return assets.Theme(src, dark, prefs, d.spacing())
}

func paints(c *ui.Context, d density, src themeTokens) paint {
	dark := c.Theme().Dark
	p := paint{
		chrome: ui.Hex(src.Surface.Chrome), canvas: ui.Hex(src.Surface.Canvas),
		elevated: ui.Hex(src.Surface.Elevated), subtle: ui.Hex(src.Surface.Subtle),
		hover: ui.Hex(src.Surface.Hover), active: ui.Hex(src.Surface.Active),
		ink: ui.Hex(src.Text.Primary), inkDesc: ui.Hex(src.Text.Description),
		ink2: ui.Hex(src.Text.Secondary), ink3: ui.Hex(src.Text.Tertiary),
		placeholder: ui.Hex(src.Text.Placeholder), inverse: ui.Hex(src.Text.Inverse),
		line: ui.Hex(src.Border.Default), control: ui.Hex(src.Border.Control),
		lineStrong:   ui.Hex(src.Border.Strong),
		track:        ui.Hex(src.Surface.Subtle),
		thumb:        ui.Hex(src.Surface.Elevated),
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
		p.focus = p.brand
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

// Package assets is the offline visual system shared by the native workbenches.
package assets

import (
	_ "embed"
	"encoding/json"

	"github.com/egoist/mygo/ui"
)

//go:embed tokens-v5.json
var tokensJSON []byte

// Resolve both scripts before the platform default. Code retains a distinct
// monospace face, including in Markdown and the diff viewer.
const (
	FontUI   = "Geist, Geist Latin Ext, Geist Vietnamese, Geist Cyrillic, Woody Sans SC, Woody Sans TC, Woody Sans JP, Woody Sans KR, Woody Sans Arabic, PingFang SC, Microsoft YaHei UI, Noto Sans CJK SC, system-ui"
	FontMono = "Geist Mono, Geist Latin Ext, Geist Vietnamese, Geist Cyrillic, Woody Sans SC, Woody Sans TC, Woody Sans JP, Woody Sans KR, Woody Sans Arabic, JetBrains Mono, monospace"
)

// Base tokens come from tokens-v5.json. Scene.Tokens applies the palette.
type tokens struct {
	Brand struct {
		AccentLight string `json:"accentLight"`
		AccentDark  string `json:"accentDark"`
	} `json:"brand"`
	Themes struct {
		Light                 Tokens `json:"light"`
		Dark                  Tokens `json:"dark"`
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

type Tokens struct {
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
	BgBase, BgSurface, BgElevated, BgHover, BgSelected, BgChip                        string
	BorderDefault, BorderInput, BorderStrong                                          string
	InkPrimary, InkDescription, InkSecondary, InkTertiary, InkPlaceholder             string
	AccentSolid, AccentOnSolid, CtaNeutral, CtaOnNeutral, AccentSolidHover, FocusRing string
	OkBg, OkText, WarnBg, WarnText, ErrBg, ErrText                                    string
	VlmBg, VlmText, OmniBg, OmniText, ImgBg, ImgText, VidBg, VidText                  string
	DiffAddBg, DiffAddText, DiffDelBg, DiffDelText                                    string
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

func (s v5Sem) theme() Tokens {
	var out Tokens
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
	out.Action.PrimaryHover = s.AccentSolidHover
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

var Design = loadTokens()

// Theme derives the window theme from the tokens, the appearance and the
// chosen density. Accent, spacing, radius and the focus ring all go through
// the theme API. WithPreferences keeps the desktop's contrast and text scale.
func Theme(src Tokens, dark bool, prefs ui.Preferences, spacing float32) *ui.Theme {
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	accent := ui.Hex(src.Action.BrandBg)
	t := base.WithPreferences(prefs)
	t = t.WithAccent(accent)
	t.Spacing = spacing
	t.Radius = float32(Design.Radius.Sm)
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
	t.Font = FontUI
	t.Success = ui.Hex(src.Semantic.SuccessText)
	t.Warning = ui.Hex(src.Semantic.WarningText)
	t.Danger = ui.Hex(src.Semantic.DangerText)
	t.Selection = ui.Hex(src.Semantic.InfoBg)
	t.Inverse = ui.Hex(src.Text.Primary)
	t.InverseText = ui.Hex(src.Text.Inverse)
	if prefs.HighContrast {
		over := Design.Themes.HighContrastOverrides.Light
		if dark {
			over = Design.Themes.HighContrastOverrides.Dark
		}
		t.Border = ui.Hex(over.BorderDefault)
		t.TextMuted = ui.Hex(over.TextSecondary)
		t.Focus = accent
		t.FocusRingWidth = float32(over.FocusRingWidth)
	}
	t.Accent = ui.Hex(src.Action.PrimaryBg)
	t.AccentHover = ui.Hex(src.Action.PrimaryHover)
	t.AccentPressed = ui.Hex(src.Action.PrimaryHover)
	t.AccentText = ui.Hex(src.Action.PrimaryText)
	t.InactiveAccent = t.Accent
	return t
}

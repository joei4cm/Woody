package assets

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/modelopts"
)

var tuneMark = Icon("tune")

// ModelMenu sits outside the transcript's scroll layout. Attach to the whole
// composer so growing a draft or resizing its pane moves the menu with it.
func ModelMenu(c *ui.Context, box, trigger ui.Element, body func()) bool {
	t := c.Theme()
	w, h := c.Size()
	r := box.Bounds()
	space := max(r.Y, h-r.Y-r.H)
	open := true
	ui.PopoverBase(c, box, &open, func(panel ui.Element) {
		Enter(c, panel).Label(locale.T(c, "切换私聊模型")).AttachTo(box, ui.AnchorTopEnd, ui.AnchorBottomEnd).
			MarginBottom(6).Width(min(376, w-20, max(280, r.W))).Padding(1).Radius(12).
			Background(t.Surface).Border(1, t.Border).Shadow(0, 5, 20, 0, ui.RGBA(0, 0, 0, .13))
		ui.Scroll(c).MaxHeight(max(80, min(h-24, space-24))).Children(func() {
			ui.Column(c).Padding(11).Gap(8).Children(body)
		})
	})
	// A header trigger on narrow devices is outside the composer. Let its
	// click (pointer up) toggle the menu without closing it on pointer down.
	return open || trigger.PressedInside()
}

// Both input surfaces expose the same choices, with touch menus on Companion.
type Choice struct{ Value, Label string }

var Efforts = []Choice{{"", "自动"}, {"low", "低"}, {"medium", "中"}, {"high", "高"}}

func EffortChoices(profile modelopts.Controls) []Choice {
	if profile.Efforts == "" {
		return Efforts
	}
	options := []Choice{{"", "自动"}}
	for _, v := range profile.Levels() {
		options = append(options, Choice{v, effortLabel(v)})
	}
	return options
}
func effortLabel(v string) string {
	switch v {
	case "off", "none":
		return "无"
	case "minimal":
		return "极低"
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	case "xhigh":
		return "极高"
	case "max":
		return "最高"
	case "ultra":
		return "超强"
	case "persistent":
		return "持续"
	}
	return v
}

func ChoiceName(c *ui.Context, choices []Choice, value string) string {
	for _, v := range choices {
		if v.Value == value {
			return locale.T(c, v.Label)
		}
	}
	return locale.T(c, effortLabel(value))
}

func GenerationFields(c *ui.Context, o *link.ChatOptions, cli string, more *bool, window link.ContextUsage, caps modelopts.Controls) {
	t := c.Theme()
	label := func(s string) { ui.Text(c, s).TextColor(t.TextMuted).FontSize(12).SingleLine().Tooltip(s) }
	effortSlider(c, caps, &o.Effort, true)
	if o.Effort != "" || caps.NoTemperature {
		o.Temperature = ""
	}
	WindowControls(c, window, caps, &o.Window, true)
	if cli != "" {
		return
	}
	const height = 48
	details := Control(c).Label(locale.T(c, "更多参数")).Height(height).Gap(6).Padding(0, 4).AlignItems(ui.Center).Radius(6)
	if details.Hovered() {
		details.Background(t.SurfaceHover)
	}
	details.Children(func() {
		Inline(c, tuneMark).TextColor(t.TextMuted)
		label(locale.T(c, "更多参数"))
		ui.Spacer(c)
		angle := float32(0)
		if *more {
			angle = 180
		}
		if !c.Preferences().ReduceMotion {
			angle = details.Animate("angle", angle, ChangeTime)
		}
		Inline(c, dropdown).TextColor(t.TextMuted).Rotate(angle)
	})
	if details.Clicked() {
		*more = !*more
	}
	if !*more {
		return
	}
	hint := locale.T(c, "选填")
	GenerationDetails(c, o, height, hint, caps.NoTemperature)
}

func GenerationDetails(c *ui.Context, o *link.ChatOptions, height float32, output string, noTemp bool) {
	t := c.Theme()
	label := func(s string) { ui.Text(c, s).TextColor(t.TextMuted).FontSize(12).SingleLine().Tooltip(s) }
	input := func(s string, p *string, hint string) ui.Element {
		return ui.TextInput(c, p).Label(s).Placeholder(hint).Height(height).FontSize(13).Padding(0, 7).Radius(6).Capitalize(ui.CapitalizeNone).Autocorrect(false)
	}
	field := func(s string, p *string, hint string) {
		ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
			label(s)
			input(s, p, hint)
		})
	}
	Enter(c, ui.Row(c)).Gap(8).Children(func() {
		field(locale.T(c, "输出上限"), &o.Output, output)
		if o.Effort == "" && !noTemp {
			field(locale.T(c, "温度"), &o.Temperature, "0 – 1")
		}
	})
	ui.Checkbox(c, &o.NoStream, locale.T(c, "关闭流式回复"))
}

// Keep machine IDs for the request and search, format the public model name for display.
func ModelName(id string) string {
	if strings.HasPrefix(id, "gpt-") {
		for _, family := range []string{"astra", "sol", "luna", "terra"} {
			if version, ok := strings.CutSuffix(id, "-"+family); ok {
				return "GPT-" + strings.TrimPrefix(version, "gpt-") + " " + strings.ToUpper(family[:1]) + family[1:]
			}
		}
	}
	return id
}

// EffortSlider uses ordinal positions. The value on the wire always comes
// from the selected model, never from an arbitrary number between ticks.
func EffortSlider(c *ui.Context, caps modelopts.Controls, value *string) {
	effortSlider(c, caps, value, c.Preferences().Pointer == ui.PointerCoarse)
}

func effortSlider(c *ui.Context, caps modelopts.Controls, value *string, touch bool) {
	if !caps.Supports(*value) {
		*value = ""
	}
	levels := EffortChoices(caps)
	if len(levels) < 2 {
		return
	}
	t := c.Theme()
	title := locale.T(c, "推理强度")
	pos := float64(0)
	for i, v := range levels {
		if *value == v.Value {
			pos = float64(i)
		}
	}
	ui.Column(c).Shrink(0).Gap(3).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			Inline(c, tuneMark).TextColor(t.TextMuted)
			ui.Text(c, title).SingleLine().Basis(0).Grow(1).FontWeight(500).FontSize(12)
			ui.Text(c, locale.T(c, levels[int(pos)].Label)).SingleLine().FontSize(12).FontWeight(550).TextColor(t.Accent)
		})
		slider := ui.StepSlider(c, &pos, 0, float64(len(levels)-1), 1).Label(title)
		if touch {
			slider.Height(48)
		}
		if slider.Changed() {
			*value = levels[int(pos)].Value
		}
		// Keep ticks and labels evenly spaced. Narrow translations can
		// show every stop. Long ones retain the endpoints and live value.
		width := float32(24)
		for _, v := range levels {
			width = max(width, 2+11*float32(utf8.RuneCountInString(locale.T(c, v.Label))))
		}
		available := slider.Bounds().W
		if available <= 0 {
			available = 256
		}
		if touch {
			// Keep every supported stop available, including translated names.
			// Wrap a second row instead of silently hiding the middle levels.
			cell := float32(48)
			for _, level := range levels {
				tw, _ := c.MeasureText(300, ui.Span{Text: locale.T(c, level.Label), Font: t.Font, Size: LabelSize(c, 12)})
				cell = max(cell, min(tw+10, 108))
			}
			// Balance rows so the final option never spans a row by itself
			// when two equal rows fit.
			columns := max(1, int(available/cell))
			rows := (len(levels) + columns - 1) / columns
			perRow := (len(levels) + rows - 1) / rows
			ui.Column(c).Role(ui.RoleRadioGroup).Label(title).Gap(2).Children(func() {
				for start := 0; start < len(levels); start += perRow {
					ui.Row(c).Children(func() {
						for _, v := range levels[start:min(start+perRow, len(levels))] {
							name := locale.T(c, v.Label)
							on := v.Value == *value
							b := Control(c).Role(ui.RoleRadio).Checked(on).Label(title + " · " + name).MinHeight(48).Basis(0).Grow(1).Radius(8).Center()
							fg := t.TextMuted
							if on {
								b.Background(t.SurfacePressed)
								fg = t.Accent
							}
							b.Children(func() { ui.Text(c, name).Shrink(1).TextAlign(ui.Center).FontSize(LabelSize(c, 12)).TextColor(fg) })
							if b.Clicked() {
								*value = v.Value
							}
						}
					})
				}
			})
			return
		}
		full := (width+4)*float32(len(levels)) <= available
		ui.Row(c).Children(func() {
			for i, v := range levels {
				if i != 0 && i != len(levels)-1 && !full {
					continue
				}
				if i != 0 {
					ui.Spacer(c)
				}
				name := locale.T(c, v.Label)
				b := Control(c).Label(title + " · " + name).Center().Height(19).Radius(4).Tooltip(name)
				if full {
					b.Width(width)
				}
				if b.Hovered() {
					b.Background(t.SurfaceHover)
				}
				fg := t.TextMuted
				if *value == v.Value {
					fg = t.Accent
				}
				b.Children(func() { ui.Text(c, name).FontSize(11).SingleLine().TextColor(fg) })
				if b.Clicked() {
					*value = v.Value
				}
			}
		})
	})
}

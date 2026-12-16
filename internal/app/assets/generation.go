package assets

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

// GenerationFields edits a draft, never the member's saved route.
func GenerationFields(c *ui.Context, o *link.ChatOptions, cli string, height float32, budget, output string) {
	t := c.Theme()
	label := func(s string) { ui.Text(c, s).TextColor(t.TextMuted).FontSize(12).SingleLine().Tooltip(s) }
	field := func(s string, p *string, hint string) {
		ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
			label(s)
			ui.TextInput(c, p).Label(s).Placeholder(hint).Height(height).FontSize(13).Padding(0, 8).Radius(6).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		})
	}
	if cli != "pi" {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			label(locale.T(c, "推理强度"))
			ui.Spacer(c)
			labels := []string{locale.T(c, "跟随成员"), locale.T(c, "低"), locale.T(c, "中"), locale.T(c, "高")}
			keys := []string{"", "low", "medium", "high"}
			value := labels[max(0, slices.Index(keys, o.Effort))]
			if ui.Select(c, &value, labels).Height(height).Shrink(1).Changed() {
				if i := slices.Index(labels, value); i >= 0 {
					o.Effort = keys[i]
					if i != 0 {
						o.Temperature = ""
					}
				}
			}
		})
	}
	ui.Row(c).Gap(8).Children(func() {
		field(locale.T(c, "上下文预算"), &o.Context, budget)
		if cli == "" {
			field(locale.T(c, "输出上限"), &o.Output, output)
			if o.Effort == "" {
				field(locale.T(c, "温度"), &o.Temperature, "0 – 1")
			}
		}
	})
	if cli == "" {
		ui.Checkbox(c, &o.NoStream, locale.T(c, "关闭流式回复"))
	}
}

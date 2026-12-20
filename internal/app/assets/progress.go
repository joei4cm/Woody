package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

// Summary is a provider's public explanation, never raw model scratch text.
// Keep it local to this row and closed after a new answer or a route change.
func SummaryToggle(c *ui.Context, text string, touch bool) bool {
	if text == "" {
		return false
	}
	label := locale.T(c, "推理摘要")
	height := float32(26)
	if touch {
		height = 48
	}
	b := Control(c).Label(label).Height(height).Shrink(1).Tooltip(label).Gap(4).AlignItems(ui.Center).Radius(6).Padding(0, 5)
	state := ui.Local(b, "summary", func() string { return "" })
	if *state != text {
		*state = ""
	}
	if b.Clicked() {
		if *state == "" {
			*state = text
		} else {
			*state = ""
		}
	}
	open := *state != ""
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		angle := float32(0)
		if open {
			angle = 90
		}
		if !c.Preferences().ReduceMotion {
			angle = b.Animate("angle", angle, ChangeTime)
		}
		Inline(c, nextChange).Rotate(angle).TextColor(c.Theme().TextMuted)
		ui.Text(c, label).SingleLine().Shrink(1).FontSize(12).TextColor(c.Theme().TextMuted)
	})
	return open
}
func SummaryBody(c *ui.Context, text string, open bool) {
	if open && text != "" {
		Enter(c, ui.Column(c).Padding(8, 12).Radius(8).Background(c.Theme().SurfaceHover)).Children(func() {
			ui.Text(c, text).Selectable().FontSize(ReadingSize(c, 13)).LineHeight(1.48)
		})
	}
}

func TaskCost(c *ui.Context, u *link.TaskUsage) {
	if u == nil || u.Calls == 0 {
		return
	}
	parts := []string{fmt.Sprintf(locale.T(c, "%d 次请求"), u.Calls)}
	if u.Reported > 0 {
		parts = append(parts, count(u.Tokens)+" tokens")
		if u.Priced == u.Calls {
			parts = append(parts, fmt.Sprintf("≈ $%.5f", u.Cost))
		}
	}
	if u.Reported < u.Calls {
		parts = append(parts, fmt.Sprintf("%s %d/%d", locale.T(c, "未返回用量"), u.Calls-u.Reported, u.Calls))
	}
	ui.Text(c, strings.Join(parts, "  ·  ")).FontSize(12).FontFeatures("tnum").TextColor(c.Theme().TextMuted)
}

// Keep the active step and the next planned step distinct. Pending approval
// takes precedence over projected work.
func NextStep(c *ui.Context, next string, waiting bool) {
	if waiting {
		ui.Text(c, locale.T(c, "等待审批")).FontSize(12).TextColor(c.Theme().Warning)
		return
	}
	if next != "" {
		label := locale.T(c, "下一步") + " · " + next
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted).Tooltip(label).SingleLine()
	}
}

// Older paired hosts send a compact string. Localize its fixed labels and
// leave provider-specific formats untouched.
func UsageLabel(c *ui.Context, raw string) string {
	if !strings.HasPrefix(raw, "输入 ") {
		return locale.T(c, raw)
	}
	tokens, price, priced := strings.Cut(raw, " · 约 $")
	var input, output int
	const format = "输入 %d · 输出 %d tokens"
	if n, err := fmt.Sscanf(tokens, format, &input, &output); n != 2 || err != nil || fmt.Sprintf(format, input, output) != tokens {
		return raw
	}
	label := fmt.Sprintf(locale.T(c, format), input, output)
	if priced {
		label += " · ≈ $" + price
	}
	return label
}

package assets

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/modelopts"
)

func count(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func WindowSize(c *ui.Context, n int) string {
	if n <= 0 {
		return locale.T(c, "未报告")
	}
	return count(n) + " tokens"
}

func share(w link.ContextUsage) float32 {
	if w.Size <= 0 || !w.Reported {
		return 0
	}
	return min(100, max(0, float32(w.Used)/float32(w.Size)*100))
}

func WindowPercent(w link.ContextUsage) string {
	if w.Size <= 0 || !w.Reported {
		return ""
	}
	if w.Used > 0 && share(w) < 1 {
		return "<1%"
	}
	if w.Used < w.Size && share(w) > 99 {
		return ">99%"
	}
	return fmt.Sprintf("%.0f%%", share(w))
}

func windowLabels(c *ui.Context, w link.ContextUsage) (string, string) {
	used, left := "—", "—"
	if w.Reported {
		used = count(w.Used)
		if w.Size > 0 {
			left = count(max(0, w.Size-w.Used))
		}
	}
	return locale.T(c, "已用") + " " + used, locale.T(c, "剩余") + " " + left
}

func WindowHint(c *ui.Context, w link.ContextUsage) string {
	used, left := windowLabels(c, w)
	return locale.T(c, "上下文窗口") + " · " + WindowSize(c, w.Size) + "\n" + locale.T(c, "上轮用量") + " · " + used + " · " + left
}

// CompactWindow keeps the exact decimal token count. Never round one
// supported size into another, e.g. 1.05M and 1M.
func CompactWindow(n int) string {
	if n >= 1000000 && n%1000 == 0 {
		return strconv.FormatFloat(float64(n)/1e6, 'f', -1, 64) + "M"
	}
	if n >= 1000 && n%1000 == 0 {
		return strconv.Itoa(n/1000) + "K"
	}
	return count(n)
}

var windowIcon = Icon("context-window")

// WindowControls uses the same host-validated values on both surfaces.
func WindowControls(c *ui.Context, w link.ContextUsage, caps modelopts.Controls, value *int, touch bool) {
	t := c.Theme()
	h := float32(26)
	if touch {
		h = 48
	}
	if *value > 0 && !w.Reported {
		w.Size = *value
	}
	label := locale.T(c, "上下文窗口")
	auto := locale.T(c, "自动")
	button := func(name string, n int) {
		b := Control(c).Checked(*value == n).Height(h).Radius(6).Grow(1).Basis(0).Center().Label(name)
		fg := t.TextMuted
		if n > 0 {
			b.Tooltip(WindowSize(c, n))
		} else {
			b.Label(label + " · " + auto)
		}
		if *value == n {
			b.Background(t.Surface).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .09))
			fg = t.Accent
		} else if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.Children(func() { ui.Text(c, name).SingleLine().FontSize(12).FontWeight(550).TextColor(fg) })
		if b.Clicked() {
			*value = n
		}
	}
	ui.Column(c).Gap(7).Shrink(0).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			Inline(c, windowIcon).TextColor(t.TextMuted)
			ui.Text(c, label).SingleLine().Grow(1).Basis(0).TextColor(t.Text).FontSize(12).FontWeight(500)
			ui.Text(c, WindowSize(c, w.Size)).SingleLine().FontSize(12).TextColor(t.TextMuted)
		})
		if caps.Standard > 0 && caps.Extended > caps.Standard {
			ui.Row(c).Background(t.SurfacePressed).Padding(3).Gap(2).Radius(8).Children(func() {
				button(auto, 0)
				button(CompactWindow(caps.Standard), caps.Standard)
				button(CompactWindow(caps.Extended), caps.Extended)
			})
		} else if caps.LocalMax > modelopts.MinLocal {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Width(68).Background(t.SurfacePressed).Padding(3).Radius(8).Children(func() { button(auto, 0) })
				pos := float64(max(modelopts.MinLocal, min(w.Size, caps.LocalMax)))
				if ui.Slider(c, &pos, modelopts.MinLocal, float64(caps.LocalMax)).Grow(1).Label(label).Height(h).Changed() {
					*value = min(caps.LocalMax, max(modelopts.MinLocal, int(math.Round(pos/1024))*1024))
					if pos >= float64(caps.LocalMax) {
						*value = caps.LocalMax
					}
				}
			})
			ui.Row(c).Padding(0, 0, 0, 78).Children(func() {
				ui.Text(c, count(modelopts.MinLocal)).FontSize(11).TextColor(t.TextMuted)
				ui.Spacer(c)
				ui.Text(c, count(caps.LocalMax)).FontSize(11).TextColor(t.TextMuted)
			})
		}
		if w.Size > 0 && w.Reported {
			col := t.Accent
			if share(w) >= 85 {
				col = ui.Hex("#C37A29")
			}
			ui.Box(c).Height(3).Background(t.SurfacePressed).Radius(2).Children(func() {
				ui.Box(c).Height(3).WidthPercent(share(w)).Radius(2).Background(col)
			})
		} else {
			ui.Box(c).Height(3)
		}
		used, left := windowLabels(c, w)
		if pct := WindowPercent(w); pct != "" {
			used += " · " + pct
		}
		if !w.Reported {
			used = locale.T(c, "上轮用量")
			left = locale.T(c, "未报告")
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, used).SingleLine().Grow(1).FontSize(11).TextColor(t.TextMuted)
			ui.Text(c, left).SingleLine().FontSize(11).TextColor(t.TextMuted)
		})
	})
}

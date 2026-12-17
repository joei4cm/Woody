package assets

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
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

// WindowMeter is a read-only snapshot of the last successful turn. Missing
// telemetry must never look like an empty window or a full bar.
func WindowMeter(c *ui.Context, w link.ContextUsage) {
	t := c.Theme()
	ui.Column(c).Gap(6).Shrink(0).Children(func() {
		row := func(first, last string) {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, first).SingleLine().FontSize(12).Grow(1).TextColor(t.TextMuted)
				ui.Text(c, last).SingleLine().FontSize(12).FontWeight(500)
			})
		}
		row(locale.T(c, "上下文窗口"), WindowSize(c, w.Size))
		if w.Size > 0 && w.Reported {
			col := t.Accent
			if share(w) >= 85 {
				col = ui.Hex("#C37A29")
			}
			ui.Box(c).Height(4).Background(t.SurfacePressed).Radius(2).Children(func() {
				ui.Box(c).Height(4).WidthPercent(share(w)).Radius(2).Background(col)
			})
		} else {
			// Keep the model rows under the pointer when telemetry disappears.
			ui.Box(c).Height(4)
		}
		used, left := windowLabels(c, w)
		if pct := WindowPercent(w); pct != "" {
			used += " · " + pct
		}
		row(used, left)
	})
}

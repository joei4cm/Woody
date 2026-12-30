package assets

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

var (
	runTool     = Icon("agent-local")
	runActivity = Icon("history")
	runError    = Icon("status-conflict")
	runCheck    = Icon("check")
	runTest     = Icon("test-flask")
	runInspect  = Icon("diff")
	runCurrent  = Icon("play")
)

func toolStep(a link.TimelineItem) bool { return strings.HasPrefix(a.Name, "↳ ") }

func stepLook(t *ui.Theme, a link.TimelineItem) (*ui.SVG, ui.Color, string) {
	icon := runCheck
	switch {
	case toolStep(a):
		icon = runTool
	case a.Name == "验证" || a.Name == "运行验证" || a.Name == "重新验证":
		icon = runTest
	case a.Name == "独立复核" || a.Name == "文件变更":
		icon = runInspect
	}
	switch a.Status {
	case "failed":
		return runError, t.Danger, "失败"
	case "started", "running":
		if icon == runCheck {
			icon = runCurrent
		}
		return icon, t.Accent, "进行中"
	case "cancelled":
		return runActivity, t.TextMuted, "已取消"
	case "idle":
		return runTest, t.TextMuted, "未运行测试"
	case "none":
		return runTest, t.TextMuted, "未找到测试"
	case "passed":
		return icon, t.Success, "通过"
	case "done":
		return icon, t.Success, "已完成"
	default:
		return runActivity, t.TextMuted, "未验证"
	}
}

// Counts describe individual observations, even when adjacent calls are folded.
// Only fold contiguous calls in the original sequence, never across errors.
func timelineFilter(c *ui.Context, items []link.TimelineItem, touch bool) int {
	counts := [3]int{len(items)}
	for _, a := range items {
		if toolStep(a) {
			counts[1]++
		}
		if a.Status == "failed" {
			counts[2]++
		}
	}
	if counts[1]+counts[2] == 0 {
		return 0
	}
	bar := ui.Row(c).Role(ui.RoleRadioGroup).Gap(4).AlignItems(ui.Center)
	selected := ui.Local(bar, "timeline-filter", func() int { return 0 })
	if counts[*selected] == 0 {
		*selected = 0
	}
	bar.Children(func() {
		for i, k := range []string{"全部", "工具调用", "失败"} {
			if counts[i] == 0 {
				continue
			}
			name := locale.T(c, k)
			height, inset := float32(32), float32(3)
			if touch {
				height, inset = 48, 9
			}
			b := Control(c).Key(k).Role(ui.RoleRadio).Checked(*selected == i).Label(name).Tooltip(name).Radius(8).MinHeight(height).Padding(inset+3, 8).Gap(6).Center()
			if touch {
				b.Grow(1).Basis(0)
			}
			b.Children(func() {
				face := Feedback(c, ui.Box(c).Absolute().ZIndex(-1).IgnoreInput(true).Top(inset).Bottom(inset).Left(0).Right(0).Radius(7))
				fg := Selection(c, b, face, i == *selected)
				ui.Text(c, name).FontSize(LabelSize(c, 12)).TextAlign(ui.Center).Shrink(1).FontWeight(550).TextColor(fg)
				if i == 2 {
					fg = c.Theme().Danger
				}
				ui.Text(c, fmt.Sprint(counts[i])).FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(fg)
			})
			if b.Clicked() {
				*selected = i
			}
		}
	})
	return *selected
}

func stepDuration(ms int64) string {
	if ms > 0 && ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	if ms >= 3600000 {
		return fmt.Sprintf("%d:%02d:%02d", ms/3600000, ms/60000%60, ms/1000%60)
	}
	return fmt.Sprintf("%d:%02d", ms/60000, ms/1000%60)
}

// Timeline renders only metadata explicitly exported by the host. The
// occurrence index distinguishes repeated calls in the same millisecond.
func Timeline(c *ui.Context, items []link.TimelineItem, expanded *string, touch bool) {
	t := c.Theme()
	height := float32(38)
	if touch {
		height = 48
	}
	filter := timelineFilter(c, items, touch)
	seen := map[string]int{}
	ids := make([]string, len(items))
	for i, a := range items {
		key := fmt.Sprintf("%d/%s", a.At, a.Name)
		seen[key]++
		ids[i] = fmt.Sprintf("%d/%s", seen[key], key)
	}
	Change(c, ui.Column(c).Gap(2), filter).Children(func() {
		for i := len(items) - 1; i >= 0; i-- {
			a := items[i]
			tool := toolStep(a)
			if filter == 1 && !tool || filter == 2 && a.Status != "failed" {
				continue
			}
			end := i
			label := locale.T(c, a.Name)
			if tool && a.Status == "done" {
				for i > 0 && items[i-1].Name == a.Name && items[i-1].Status == "done" {
					i--
				}
				if i != end {
					label += fmt.Sprintf(" × %d", end-i+1)
					a.Duration = max(0, a.At+a.Duration-items[i].At)
					a.At = items[i].At
				}
			}
			id := ids[i]
			active := *expanded == id
			icon, col, status := stepLook(t, a)
			badge := locale.T(c, status)
			at := time.UnixMilli(a.At)
			live := a.Status == "started" || a.Status == "running"
			line := Control(c).Key(id).Label(label+" · "+badge).MinHeight(height).Padding(5, 8).Radius(8).Gap(8).AlignItems(ui.Center)
			if active || line.Hovered() || line.Focused() {
				line.Background(t.SurfaceHover)
			} else if live || a.Status == "failed" {
				line.Background(col.Alpha(.064))
			}
			Change(c, line, a.Status).Children(func() {
				mark := col
				if a.Status == "done" {
					mark = t.TextMuted
				}
				ui.Box(c).Size(24, 24).Radius(8).Background(mark.Alpha(.09)).Center().Children(func() { Inline(c, icon).TextColor(mark) })
				ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
					ui.Text(c, strings.TrimPrefix(label, "↳ ")).SingleLine().FontSize(13).FontWeight(550).Tooltip(label)
					if !active && end == i && (live || a.Status == "failed") && a.Detail != "" {
						ui.Text(c, a.Detail).FontSize(11.5).TextColor(t.TextMuted).SingleLine()
					}
				})
				ui.Text(c, badge).FontSize(11.5).MaxWidthPercent(32).SingleLine().Tooltip(badge).TextColor(col)
				elapsed := a.Duration
				if live {
					elapsed = max(0, time.Since(at).Milliseconds())
					if c.WindowActive() && line.InView() {
						c.After(time.Second)
					}
				}
				txt := "—"
				if elapsed > 0 || live {
					txt = stepDuration(elapsed)
				}
				ui.Text(c, txt).FontFeatures("tnum").FontSize(11.5).TextColor(t.TextMuted).Tooltip(at.Format("15:04:05"))
				angle := float32(0)
				if active {
					angle = 90
				}
				if !c.Preferences().ReduceMotion {
					angle = line.Animate("expanded", angle, ChangeTime)
				}
				Inline(c, nextChange).TextColor(t.TextMuted).Rotate(angle)
			})
			if line.Clicked() {
				if active {
					*expanded = ""
				} else {
					*expanded = id
				}
			}
			if active {
				Enter(c, ui.Column(c).Padding(5, 12, 10, 12).Gap(5)).Children(func() {
					for j := i; j <= end; j++ {
						detail := items[j].Detail
						if detail == "" {
							detail = locale.T(c, items[j].Name)
						}
						ui.Text(c, time.UnixMilli(items[j].At).Format("15:04:05")+"  ·  "+badge).FontFeatures("tnum").FontSize(11).TextColor(col)
						ui.Text(c, detail).Selectable().FontSize(12)
					}
				})
			}
		}
	})
}

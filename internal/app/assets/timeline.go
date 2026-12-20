package assets

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/link"
	"woody/internal/locale"
)

// Render newest first, with stable identity as steps finish or arrive.
// An expanded step only shows metadata explicitly exported by the host.
func Timeline(c *ui.Context, items []link.TimelineItem, expanded *string, touch bool) {
	t := c.Theme()
	height := float32(32)
	if touch {
		height = 48
	}
	for i := len(items) - 1; i >= 0; i-- {
		a := items[i]
		// Collapse only adjacent successful tool observations. Do not hide
		// a failure, approval, or a live invocation inside a rollup.
		end := i
		label := locale.T(c, a.Name)
		if strings.HasPrefix(a.Name, "↳ ") && a.Status == "done" {
			for i > 0 && items[i-1].Name == a.Name && items[i-1].Status == "done" {
				i--
			}
			if i != end {
				label += fmt.Sprintf(" × %d", end-i+1)
				a.Duration = max(0, a.At+a.Duration-items[i].At)
				a.At = items[i].At
			}
		}
		id := fmt.Sprintf("%d/%s", a.At, a.Name)
		active := *expanded == id
		col, status := t.Success, "已完成"
		switch a.Status {
		case "failed":
			col, status = t.Danger, "失败"
		case "started", "running":
			col, status = t.Accent, "进行中"
		case "cancelled":
			col, status = t.TextMuted, "已取消"
		case "idle":
			col, status = t.TextMuted, "未运行测试"
		case "none":
			col, status = t.TextMuted, "未找到测试"
		}
		badge := locale.T(c, status)
		at := time.UnixMilli(a.At)
		line := Control(c).Key(fmt.Sprintf("%d/%s", i, id)).Label(label+" · "+badge).MinHeight(height).Padding(2, 8).Radius(6).Gap(9).AlignItems(ui.Center)
		if active || line.Hovered() {
			line.Background(t.SurfaceHover)
		}
		Change(c, line, id+a.Status).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(3).Children(func() {
				ui.Box(c).Height(6).Width(1).Background(t.Border)
				ui.Box(c).Size(7, 7).Radius(4).Background(col)
				ui.Box(c).Height(6).Width(1).Background(t.Border)
			})
			ui.Text(c, label).SingleLine().FontSize(13).Basis(0).Grow(1)
			ui.Text(c, badge).FontSize(11).TextColor(col)
			elapsed := a.Duration
			if a.Status == "started" || a.Status == "running" {
				elapsed = max(0, time.Since(at).Milliseconds())
				if c.WindowActive() && line.InView() {
					c.After(time.Second)
				}
			}
			txt := at.Format("15:04:05")
			if elapsed >= 1000 {
				txt = fmt.Sprintf("%d:%02d", elapsed/60000, elapsed/1000%60)
			}
			ui.Text(c, txt).FontFeatures("tnum").FontSize(11).TextColor(t.TextMuted)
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
			detail := a.Detail
			if detail == "" {
				detail = label
			}
			Enter(c, ui.Column(c).Padding(4, 12, 10, 24).Gap(3)).Children(func() {
				ui.Text(c, at.Format("15:04:05")+" · "+badge).FontSize(11).TextColor(col)
				if end == i {
					ui.Text(c, detail).Selectable().FontSize(12)
				} else {
					for j := i; j <= end; j++ {
						s := items[j].Detail
						if s == "" {
							s = items[j].Name
						}
						ui.Text(c, time.UnixMilli(items[j].At).Format("15:04:05")+"  "+s).Selectable().FontSize(12)
					}
				}
			})
		}
	}
}

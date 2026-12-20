package assets

import (
	"fmt"
	"path"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

var previousChange = Icon("back")
var nextChange = Icon("forward")
var testLocation = Icon("status-conflict")
var quoteLocation = Icon("quote")

func changeName(file string, p link.ChangePoint) string {
	if p.Line < 0 {
		return fmt.Sprintf("%s:−%d", file, -p.Line)
	}
	return fmt.Sprintf("%s:%d", file, p.Line)
}

type ChangeControls struct {
	Touch, Busy bool
	Cite        func(string)
	OffPage     bool
}

// ChangeMap is a navigator, not a progress indicator. Visiting a hunk does
// not accept it. The host supplies file indices, never a link to open.
func ChangeMap(c *ui.Context, files []string, points []link.ChangePoint, at int, controls ChangeControls) int {
	touch, busy, cite := controls.Touch, controls.Busy, controls.Cite
	if len(points) == 0 || len(points) > 256 {
		return -1
	}
	trace, count := -1, 0
	for i, p := range points {
		if p.File < 0 || p.File >= len(files) || p.Line == 0 || p.Row < 1 || p.Added < 0 || p.Removed < 0 {
			return -1
		}
		if p.Trace {
			count++
			if trace < 0 || trace <= at && i > at {
				trace = i
			}
		}
	}
	if len(points) == 1 && count == 0 && cite == nil {
		return -1
	}
	at = max(0, min(at, len(points)-1))
	current := points[at]
	name := files[current.File]
	dest := -1
	t := c.Theme()
	size := float32(30)
	if touch {
		size = 48
	}
	nav := ui.Row(c).Padding(2, 10).Gap(4).AlignItems(ui.Center).Direction(ui.LeftToRight).Background(t.Surface)
	nav.Children(func() {
		// The filename is also a large return target after manual scrolling.
		target := changeName(name, current)
		home := Control(c).Label(target).Tooltip(target).Height(size).Basis(0).Grow(1).Radius(7).Padding(0, 6).Disabled(busy).AlignItems(ui.Center)
		if home.Hovered() {
			home.Background(t.SurfaceHover)
		}
		home.Children(func() {
			Change(c, ui.Column(c).Gap(3).Basis(0).Grow(1), target).Children(func() {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, path.Base(name)).SingleLine().Shrink(1).FontSize(12).FontWeight(550)
					ui.Text(c, changeName("", current)).FontSize(12).Shrink(0).TextColor(t.TextMuted).FontFeatures("tnum")
					if !touch {
						ui.Text(c, fmt.Sprintf("  +%d ", current.Added)).FontSize(11).TextColor(t.Success)
						ui.Text(c, fmt.Sprintf("−%d", current.Removed)).FontSize(11).TextColor(t.Danger)
					}
				})
				if touch {
					changeTicks(c, points, at)
				}
			})
		})
		if home.Clicked() && !busy {
			dest = at
		}
		if !touch {
			// At most twelve hit targets even if the patch has hundreds of hunks.
			ui.Row(c).Gap(2).AlignItems(ui.Center).Basis(0).Grow(1.4).Children(func() {
				start, end := changeWindow(len(points), at, 12)
				for i := start; i < end; i++ {
					p := points[i]
					label := changeName(files[p.File], p)
					b := Control(c).Label(fmt.Sprintf("%d · %s", i+1, label)).Tooltip(fmt.Sprintf("%s   +%d −%d", label, p.Added, p.Removed)).Disabled(busy).Height(size).Radius(4).Basis(0).Grow(1).Center()
					if b.Hovered() || b.Focused() {
						b.Background(t.SurfaceHover)
					}
					b.Children(func() { changeTick(c, p, i == at) })
					if b.Clicked() && !busy {
						dest = i
					}
				}
			})
		}
		if cite != nil {
			title := locale.T(c, "代码引用")
			b := Control(c).Size(size, size).Center().Radius(7).Label(title).Tooltip(title + " · " + target).Disabled(busy || controls.OffPage)
			b.Children(func() { PressIcon(c, b, quoteLocation).TextColor(t.TextMuted) })
			if b.Clicked() && !busy && !controls.OffPage {
				row := fmt.Sprintf(locale.T(c, "新文件第 %d 行"), current.Line)
				if current.Line < 0 {
					row = fmt.Sprintf(locale.T(c, "原文件第 %d 行"), -current.Line)
				}
				cite(name + " · " + row)
			}
		}
		if count > 0 {
			title := locale.T(c, "定位测试输出中的行")
			destName := changeName(files[points[trace].File], points[trace])
			b := Control(c).Height(size).MinWidth(size).Center().Gap(4).Radius(7).Padding(0, 6).Disabled(busy).Label(title).Tooltip(title + " · " + destName)
			b.Children(func() {
				iconFace(c, b, size, t.Danger.Alpha(.09))
				PressIcon(c, b, testLocation).TextColor(t.Danger)
				if !touch {
					ui.Text(c, fmt.Sprint(count)).FontSize(12).TextColor(t.Danger)
				}
			})
			if b.Clicked() && !busy {
				dest = trace
			}
		}
		if len(points) > 1 {
			arrow := func(icon *ui.SVG, label string, n int) {
				title := locale.T(c, label)
				tip := title
				if !touch {
					if icon == previousChange {
						tip += " · Shift F7"
					} else {
						tip += " · F7"
					}
				}
				b := Control(c).Size(size, size).Radius(7).Center().Disabled(busy).Label(title).Tooltip(tip)
				if b.Hovered() || b.Focused() {
					b.Background(t.SurfaceHover)
				}
				b.Children(func() { PressIcon(c, b, icon).TextColor(t.Text) })
				if b.Clicked() && !busy {
					dest = n
				}
			}
			arrow(previousChange, "上一处改动", (at+len(points)-1)%len(points))
			ui.Text(c, fmt.Sprintf("%d / %d", at+1, len(points))).FontFeatures("tnum").FontSize(12).TextColor(t.TextMuted).SingleLine()
			arrow(nextChange, "下一处改动", (at+1)%len(points))
		}
	})
	return dest
}

func changeWindow(count, at, limit int) (int, int) {
	start := max(0, min(at-limit/2, count-limit))
	return start, min(start+limit, count)
}

func changeTicks(c *ui.Context, points []link.ChangePoint, at int) {
	ui.Row(c).AlignItems(ui.Center).Gap(2).Height(8).Children(func() {
		start, end := changeWindow(len(points), at, 10)
		for i := start; i < end; i++ {
			ui.Row(c).Height(8).Basis(0).Grow(1).Children(func() { changeTick(c, points[i], i == at) })
		}
	})
}

func changeTick(c *ui.Context, p link.ChangePoint, active bool) {
	t := c.Theme()
	h, alpha := float32(4), float32(.48)
	if active {
		h, alpha = 7, 1
	}
	row := ui.Row(c).Height(h).AlignSelf(ui.Center).Grow(1).Basis(0).Radius(2).Clip()
	if p.Trace {
		row.InsetShadow(0, 0, 0, 1, t.Danger)
	}
	row.Children(func() {
		if p.Added > 0 {
			Feedback(c, ui.Box(c)).Height(h).Grow(float32(p.Added)).Basis(0).Background(t.Success.Alpha(alpha))
		}
		if p.Removed > 0 {
			Feedback(c, ui.Box(c)).Height(h).Grow(float32(p.Removed)).Basis(0).Background(t.Danger.Alpha(alpha))
		}
	})
}

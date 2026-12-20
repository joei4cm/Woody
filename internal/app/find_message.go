package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
)

// Search in place. Keep every turn in its original order, including context
// around a match. One-based jumps are consumed when the row is mounted.
type transcriptFind struct {
	onAnswer           bool
	open, focus        bool
	text               string
	index, jump, match int
}

func (f *transcriptFind) toggle(c *ui.Context, p paint, shortcut bool) {
	label := locale.T(c, "查找消息")
	if glyph(c, p, iconSearch, label, label+" · "+locale.Shortcut("Ctrl F"), f.open, false, true) || shortcut {
		f.open = !f.open
		f.focus = f.open
	}
}
func (f *transcriptFind) bar(c *ui.Context, p paint, n int, fields func(int) (string, string)) {
	f.jump, f.match = 0, 0
	if !f.open {
		return
	}
	ui.Row(c).AlignSelf(ui.End).Width(420).MaxWidthPercent(100).Padding(3, 12).Gap(6).AlignItems(ui.Center).Children(func() {
		label := locale.T(c, "查找消息")
		field := assets.Field(c, &f.text, 28).Label(label).Placeholder(label).Grow(1).Basis(0)
		opening := f.focus
		if f.focus {
			field.Focus()
			f.focus = false
		}
		if field.Shortcut(0, ui.KeyEscape) {
			f.open = false
			return
		}
		q := assets.SearchTerms(f.text)
		var matches []int
		if len(q) > 0 {
			for i := range n {
				a, b := fields(i)
				if q.Matches(a, b) {
					matches = append(matches, i+1)
				}
			}
		}
		move := field.Changed()
		if move {
			f.index = len(matches) - 1
		}
		if f.index < 0 || f.index >= len(matches) {
			f.index = 0
		}
		total := len(matches)
		cur := 0
		if total > 0 {
			cur = f.index + 1
		}
		ui.Text(c, fmt.Sprintf("%d / %d", cur, total)).FontSize(12).FontFeatures("tnum").TextColor(p.ink2)
		prev := locale.T(c, "上一个匹配项")
		next := locale.T(c, "下一个匹配项")
		if glyph(c, p, iconBack, prev, prev, false, total == 0, true) || field.Shortcut(0, ui.KeyUp) {
			f.index--
			move = true
		}
		if glyph(c, p, iconForward, next, next, false, total == 0, true) || field.Shortcut(0, ui.KeyDown) || field.Submitted() {
			f.index++
			move = true
		}
		if total > 0 {
			f.index = (f.index + total) % total
			f.match = matches[f.index]
			question, _ := fields(f.match - 1)
			f.onAnswer = !q.Matches(question)
			if move || opening {
				f.jump = f.match
			}
		}
		if glyph(c, p, iconClose, locale.T(c, "关闭"), locale.T(c, "关闭"), false, false, true) {
			f.open = false
			f.text = ""
		}
	})
}
func (f *transcriptFind) reveal(c *ui.Context, row ui.Element, i int, answer bool) {
	if f.onAnswer != answer {
		return
	}
	if f.match == i+1 {
		row.Background(c.Theme().Accent.Alpha(.065)).Radius(8)
	}
	if f.jump == i+1 {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
	}
}

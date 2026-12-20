package assets

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type Pair struct{ Old, New int }

// Pair consecutive deletion/insertion runs without inventing source lines.
// A missing side is -1. Both sides retain the original unified row index.
func PairRows(lines []PatchLine) []Pair {
	out := make([]Pair, 0, len(lines))
	for i := 0; i < len(lines); {
		if lines[i].Kind == 'f' && strings.HasPrefix(lines[i].Text, "--- ") && i+1 < len(lines) && lines[i+1].Kind == 'f' && strings.HasPrefix(lines[i+1].Text, "+++ ") {
			out = append(out, Pair{i, i + 1})
			i += 2
			continue
		}
		if lines[i].Kind != '-' && lines[i].Kind != '+' {
			out = append(out, Pair{i, i})
			i++
			continue
		}
		mid := i
		for mid < len(lines) && lines[mid].Kind == '-' {
			mid++
		}
		end := mid
		for end < len(lines) && lines[end].Kind == '+' {
			end++
		}
		for k := 0; k < max(mid-i, end-mid); k++ {
			p := Pair{-1, -1}
			if i+k < mid {
				p.Old = i + k
			}
			if mid+k < end {
				p.New = mid + k
			}
			out = append(out, p)
		}
		i = end
	}
	return out
}
func (p Pair) Index() int {
	if p.New >= 0 {
		return p.New
	}
	return p.Old
}
func PairIndex(rows []Pair, i int) int {
	for k, p := range rows {
		if p.New == i || p.Old == i {
			return k
		}
	}
	return i
}

func (fonts Typefaces) SplitRow(c *ui.Context, lines []PatchLine, pair Pair, mark *ReadingPoint, touch bool, comment func(int)) {
	t := c.Theme()
	if pair.Old == pair.New && lines[pair.Old].Kind != ' ' {
		r := lines[pair.Old]
		bg, fg := r.Colors(t)
		text := fonts.Monospace(ui.Text(c, r.Text).Direction(ui.LeftToRight).TextColor(fg).Padding(4, 12).Background(bg)).FontSize(fonts.CodeSize(c, 12))
		if mark != nil {
			mark.Mark(c, text, pair.Old+1)
		}
		return
	}
	ui.Row(c).Direction(ui.LeftToRight).Gap(1).Background(t.Border).Children(func() {
		for side, i := range []int{pair.Old, pair.New} {
			if i < 0 {
				ui.Box(c).Grow(1).Basis(0).Background(t.Surface)
				continue
			}
			r := lines[i]
			bg, fg := r.Colors(t)
			if bg == (ui.Color{}) {
				bg = t.Background
			}
			cell := Control(c).Basis(0).Grow(1).Padding(3, 6).Gap(7).Background(bg).AlignItems(ui.Start)
			if touch && (r.Kind == '+' || r.Kind == '-') {
				cell.MinHeight(48)
			}
			if cell.Hovered() {
				cell.Background(t.SurfaceHover)
			}
			if mark != nil {
				mark.Mark(c, cell, i+1)
			}
			if cell.Clicked() && comment != nil && (r.Old > 0 || r.New > 0) {
				comment(i)
			}
			cell.Children(func() {
				n := r.Old
				if side == 1 {
					n = r.New
				}
				num := ""
				if n > 0 {
					num = fmt.Sprint(n)
				}
				fonts.Monospace(ui.Text(c, num).TextColor(t.TextMuted).Width(34).TextAlign(ui.End)).FontSize(fonts.CodeSize(c, 11))
				var code ui.Element
				if spans := InlinePatch(lines, i, true, t); len(spans) > 0 {
					code = ui.RichText(c, spans...)
				} else {
					code = ui.Text(c, strings.TrimPrefix(r.Text, " "))
				}
				fonts.Monospace(code.TextColor(fg).Direction(ui.LeftToRight).Grow(1).Basis(0)).FontSize(fonts.CodeSize(c, 13)).LineHeight(1.5).TabSize(4)
			})
		}
	})
}

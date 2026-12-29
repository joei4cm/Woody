package assets

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

type chapterKind int

const (
	allTurns chapterKind = iota
	codeTurns
	fileTurns
)

func hasBlock(s string) bool {
	return strings.Contains(s, "~~~") || strings.Contains(s, "```") || isPatch(s)
}

// Start near the match even when the answer is much longer than a preview.
// Lowercasing can change byte lengths. Map back via rune offsets, never
// slice the original string at a byte offset in the folded copy.
func matchExcerpt(s string, q Query) string {
	if len(q) == 0 {
		return excerpt(s)
	}
	lower := strings.ToLower(s)
	at := len(lower)
	for _, term := range q {
		if i := termIndex(lower, term); i >= 0 && i < at {
			at = i
		}
	}
	if at == len(lower) {
		return excerpt(s)
	}
	skip := utf8.RuneCountInString(lower[:at]) - 9
	if skip <= 6 {
		return excerpt(s)
	}
	for skip > 0 {
		_, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		skip--
	}
	return "… " + excerpt(s)
}

func chapterLine(c *ui.Context, s string, q Query) ui.Element {
	if len(q) == 0 {
		return ui.Text(c, s)
	}
	lower, original := strings.ToLower(s), []rune(s)
	var spans []ui.Span
	t := c.Theme()
	// Cap the span count for repeated single-letter searches.
	for len(lower) > 0 && len(spans) < 16 {
		best, word := len(lower), ""
		for _, term := range q {
			if term == "" {
				continue
			}
			if i := termIndex(lower, term); i >= 0 && (i < best || i == best && len(term) > len(word)) {
				best, word = i, term
			}
		}
		if word == "" {
			break
		}
		prefix := utf8.RuneCountInString(lower[:best])
		end := prefix + utf8.RuneCountInString(word)
		if prefix > 0 {
			spans = append(spans, ui.Span{Text: string(original[:prefix])})
		}
		spans = append(spans, ui.Span{Text: string(original[prefix:end]), Color: t.Accent, Weight: 650, Background: t.Surface.Mix(t.Accent, .12)})
		lower, original = lower[best+len(word):], original[end:]
	}
	if len(spans) == 0 {
		return ui.Text(c, s)
	}
	if len(original) > 0 {
		spans = append(spans, ui.Span{Text: string(original)})
	}
	return ui.RichText(c, spans...)
}

func (s *Outline) tabs(c *ui.Context, idx *outlineIndex, touch bool) bool {
	if idx.count[codeTurns]+idx.count[fileTurns] == 0 && s.kind == allTurns {
		return false
	}
	h := float32(30)
	if touch {
		h = 48
	}
	changed := false
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		for k, label := range []string{"全部", "代码片段", "文件与媒体"} {
			kind := chapterKind(k)
			if idx.count[k] == 0 && s.kind != kind {
				continue
			}
			title := locale.T(c, label)
			b := Control(c).Key(k).Label(title).Tooltip(title).Height(h).Center().Shrink(1)
			b.Children(func() {
				face := Feedback(c, ui.Row(c).Gap(5).Height(26).Center().Padding(0, 8).Radius(7).Shrink(1))
				fg := Selection(c, b, face, s.kind == kind)
				face.Children(func() {
					if kind != allTurns {
						icon := outlineCode
						if kind == fileTurns {
							icon = outlineAttach
						}
						Inline(c, icon).TextColor(fg)
					}
					ui.Text(c, title).SingleLine().Shrink(1).FontSize(12).FontWeight(550).TextColor(fg)
					ui.Text(c, fmt.Sprint(idx.count[k])).FontFeatures("tnum").FontSize(11).TextColor(fg)
				})
			})
			if b.Clicked() {
				s.kind = kind
				changed = true
			}
		}
	})
	return changed
}

var upChapter, downChapter = Icon("up"), Icon("down")

// ReadingRail operates on existing one-based message anchors. It never
// submits a prompt, changes a draft or synthesizes transcript content.
func ReadingRail(c *ui.Context, point *ReadingPoint, starts []int, touch bool) bool {
	latest := false
	at := 0
	for i, v := range starts {
		if v <= point.Visible {
			at = i
		}
	}
	h := float32(30)
	if touch {
		h = 48
	}
	t := c.Theme()
	ui.Row(c).Center().Height(h).Children(func() {
		Enter(c, ui.Row(c).Gap(2).Shrink(1).AlignItems(ui.Center).Center()).Children(func() {
			if len(starts) > 1 {
				jump := func(k int, icon *ui.SVG, key string) {
					title := locale.T(c, key)
					b := Control(c).Size(h, h).Center().Disabled(k < 0 || k >= len(starts)).Label(title).Tooltip(title)
					b.Children(func() {
						face := ui.Box(c).Size(24, 24).Radius(7).Center()
						fg := Selection(c, b, face, false)
						if k < 0 || k >= len(starts) {
							fg = t.TextMuted.Alpha(.48)
						}
						face.Children(func() { PressIcon(c, b, icon).TextColor(fg) })
					})
					if b.Clicked() && k >= 0 && k < len(starts) {
						point.Jump = starts[k]
						c.After(time.Millisecond)
					}
				}
				jump(at-1, upChapter, "上一轮")
				ui.Text(c, fmt.Sprintf("%02d / %02d", at+1, len(starts))).SingleLine().FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
				jump(at+1, downChapter, "下一轮")
				ui.Box(c).Size(1, 14).Background(t.Border).Margin(0, 6)
			}
			title := locale.T(c, "回到最新")
			b := Control(c).Label(title).Height(h).Center().Shrink(1).Tooltip(title)
			b.Children(func() {
				face := ui.Row(c).Height(25).Center().Gap(4).Radius(7).Padding(0, 8).Shrink(1)
				Selection(c, b, face, false)
				face.Children(func() {
					PressIcon(c, b, downChapter).TextColor(t.Accent)
					ui.Text(c, title).FontSize(12).FontWeight(550).TextColor(t.Accent).SingleLine().Shrink(1)
				})
			})
			latest = b.Clicked()
		})
	})
	return latest
}

func TurnStarts(n int) []int {
	starts := make([]int, n)
	for i := range starts {
		starts[i] = 2*i + 1
	}
	return starts
}

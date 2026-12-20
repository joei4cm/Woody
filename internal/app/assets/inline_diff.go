package assets

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// Pair only short, equally sized replacement runs. Avoid a quadratic diff
// on generated files and never guess where an inserted line belongs.
func pairLine(rows []PatchLine, i int) int {
	const limit = 8
	if rows[i].Kind != '-' && rows[i].Kind != '+' {
		return -1
	}
	start := i
	for start > 0 && rows[start-1].Kind == rows[i].Kind {
		start--
		if i-start >= limit {
			return -1
		}
	}
	mid := start
	if rows[i].Kind == '+' {
		for start > 0 && rows[start-1].Kind == '-' {
			start--
			if mid-start > limit {
				return -1
			}
		}
	} else {
		for mid < len(rows) && rows[mid].Kind == '-' {
			mid++
			if mid-start > limit {
				return -1
			}
		}
	}
	if mid == start {
		return -1
	}
	end := mid
	for end < len(rows) && rows[end].Kind == '+' {
		end++
		if end-mid > limit {
			return -1
		}
	}
	if end-mid != mid-start {
		return -1
	}
	if i < mid {
		return i + mid - start
	}
	return i - (mid - start)
}

// Compare complete runes. Leave complex joined graphemes intact by opting
// out of inline emphasis, preserving font shaping and copy behavior.
func inlineRange(a, b string) (int, int) {
	if len(a) > 2048 || len(b) > 2048 || a == b {
		return 0, 0
	}
	complex := func(r rune) bool {
		return unicode.IsMark(r) || r == '\u200d' || r >= 0x1f1e6 && r <= 0x1f1ff || r >= 0x1f3fb && r <= 0x1f3ff
	}
	if strings.IndexFunc(a, complex) >= 0 || strings.IndexFunc(b, complex) >= 0 {
		return 0, 0
	}
	left := 0
	for left < len(a) && left < len(b) && a[left] == b[left] {
		left++
	}
	for left > 0 && left < len(a) && !utf8.RuneStart(a[left]) {
		left--
	}
	end, other := len(a), len(b)
	for end > left && other > left && a[end-1] == b[other-1] {
		end--
		other--
	}
	for end < len(a) && !utf8.RuneStart(a[end]) {
		end++
	}
	if left == end || strings.TrimSpace(a[:left]+a[end:]) == "" {
		return 0, 0
	}
	return left, end
}

// InlinePatch returns the original text split into at most three spans.
// Desktop already renders its +/- gutter, handheld and markdown retain it.
func InlinePatch(rows []PatchLine, i int, marker bool, t *ui.Theme) []ui.Span {
	j := pairLine(rows, i)
	if j < 0 {
		return nil
	}
	a, b := rows[i].Text, rows[j].Text
	if len(a) < 2 || len(b) < 2 {
		return nil
	}
	l, r := inlineRange(a[1:], b[1:])
	if r == 0 {
		return nil
	}
	if marker {
		l++
		r++
	} else {
		a = a[1:]
	}
	_, fg := rows[i].Colors(t)
	spans := make([]ui.Span, 0, 3)
	if l > 0 {
		spans = append(spans, ui.Span{Text: a[:l], Color: fg})
	}
	spans = append(spans, ui.Span{Text: a[l:r], Background: fg.Alpha(.22), Color: fg})
	if r < len(a) {
		spans = append(spans, ui.Span{Text: a[r:], Color: fg})
	}
	return spans
}

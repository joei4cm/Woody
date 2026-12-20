package assets

import (
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// A line's prefix alone is ambiguous. For example, "+++ value" inside a
// hunk adds "++ value". Track both ranges until the hunk is exhausted.
type PatchLine struct {
	Text     string
	Kind     byte
	Old, New int
}

var hunkHeader = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)

func PatchLines(lines []string) []PatchLine {
	rows := make([]PatchLine, len(lines))
	old, next, left, right := 0, 0, 0, 0
	count := func(v string) int {
		if v == "" {
			return 1
		}
		n, _ := strconv.Atoi(v)
		return n
	}
	for i, line := range lines {
		r := &rows[i]
		r.Text = line
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			r.Kind = '@'
			left, right = 0, 0
			if m := hunkHeader.FindStringSubmatch(line); m != nil {
				old, next = count(m[1]), count(m[3])
				left, right = count(m[2]), count(m[4])
			}
		case strings.HasPrefix(line, "diff --git "):
			left, right = 0, 0
			r.Kind = '@'
		case left == 0 && right == 0 && (strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ")):
			r.Kind = 'f'
		case line[0] == '-':
			r.Kind = '-'
			if left > 0 {
				r.Old = old
				old++
				left--
			}
		case line[0] == '+':
			r.Kind = '+'
			if right > 0 {
				r.New = next
				next++
				right--
			}
		case line[0] == ' ' && left > 0 && right > 0:
			r.Kind = ' '
			r.Old, r.New = old, next
			old++
			next++
			left--
			right--
		}
	}
	return rows
}

func (r PatchLine) Colors(t *ui.Theme) (bg, fg ui.Color) {
	semantic := &Design.Themes.Light.Semantic
	if t.Dark {
		semantic = &Design.Themes.Dark.Semantic
	}
	switch r.Kind {
	case '+':
		return ui.Hex(semantic.DiffAddBg), t.Success
	case '-':
		return ui.Hex(semantic.DiffDelBg), t.Danger
	case '@':
		return t.SurfacePressed, t.Accent
	case 'f':
		return t.SurfaceHover, t.TextMuted
	}
	return ui.Color{}, t.Text
}

// Group consecutive rows by tone. Very large patches use bounded rich text
// chunks to keep all lines visible and colored without a widget per line.
func (fonts Typefaces) Patch(c *ui.Context, src string) {
	fonts.PatchAt(c, src, nil)
}

// PatchAt keeps syntax grouping intact while allowing a mobile review
// to reveal a line without building a control for every line of a large file.
func (fonts Typefaces) PatchAt(c *ui.Context, src string, point *ReadingPoint) {
	fonts.patchRows(c, PatchLines(strings.Split(strings.TrimSuffix(src, "\n"), "\n")), point)
}

func (fonts Typefaces) patchRows(c *ui.Context, rows []PatchLine, point *ReadingPoint) {
	t := c.Theme()
	fonts.Monospace(ui.Column(c).Direction(ui.LeftToRight).AlignSelf(ui.Stretch)).FontSize(fonts.CodeSize(c, 13)).LineHeight(1.55).TabSize(4).Children(func() {
		large := len(rows) > 256
		for i := 0; i < len(rows); {
			j := i + 1
			for j < len(rows) && j-i < 64 && (large || rows[j].Kind == rows[i].Kind) && (point == nil || j-i < 16 && !point.Break(j)) {
				j++
			}
			row := patchGroup(c, rows, i, j, large, t)
			if point != nil {
				point.Observe(c, row, i+1)
			}
			i = j
		}
	})
}

// Row coordinates never depend on how many spans the highlighter emits.
func patchGroup(c *ui.Context, rows []PatchLine, from, to int, mixed bool, t *ui.Theme) ui.Element {
	var spans []ui.Span
	var plain strings.Builder
	for i := from; i < to; i++ {
		bg, fg := rows[i].Colors(t)
		parts := InlinePatch(rows, i, true, t)
		if !mixed && len(parts) == 0 && len(spans) == 0 {
			if i != from {
				plain.WriteByte('\n')
			}
			plain.WriteString(rows[i].Text)
			continue
		}
		if i != from {
			if len(spans) == 0 {
				spans = append(spans, ui.Span{Text: plain.String(), Color: fg})
			}
			spans = append(spans, ui.Span{Text: "\n"})
		}
		if len(parts) == 0 {
			spans = append(spans, ui.Span{Text: rows[i].Text, Color: fg, Background: bg})
			continue
		}
		for j := range parts {
			if parts[j].Background == (ui.Color{}) {
				parts[j].Background = bg
			}
		}
		spans = append(spans, parts...)
	}
	bg, fg := rows[from].Colors(t)
	if len(spans) == 0 {
		return ui.Text(c, plain.String()).Padding(1, 10).Background(bg).TextColor(fg).Selectable()
	}
	row := ui.RichText(c, spans...).Padding(0, 10).Selectable()
	if !mixed {
		row.Padding(1, 10).Background(bg)
	}
	return row
}

func isPatch(text string) bool {
	return strings.HasPrefix(text, "diff --git ") || hunkHeader.MatchString(text) ||
		strings.HasPrefix(text, "--- ") && strings.Contains(text, "\n+++ ") && strings.Contains(text, "\n@@ ")
}

func (fonts Typefaces) codeBlock(c *ui.Context, b *markdown.CodeBlockView) {
	lang := strings.ToLower(b.Language)
	patch := lang == "diff" || lang == "patch" || lang == "udiff" || lang == "" && isPatch(b.Code())
	touch := c.Preferences().Pointer == ui.PointerCoarse || runtime.GOOS == "android" || runtime.GOOS == "ios"
	if !patch && !touch {
		if c.Direction() == ui.RightToLeft {
			ui.Column(c).Direction(ui.LeftToRight).AlignSelf(ui.Stretch).Children(func() { markdown.DefaultCodeBlock(c, b).FontFeatures(codeFeatures) })
		} else {
			markdown.DefaultCodeBlock(c, b).FontFeatures(codeFeatures)
		}
		return
	}
	t := c.Theme()
	if patch {
		lang = "diff"
	}
	ui.Column(c).Direction(ui.LeftToRight).Role(ui.RoleGroup).Label("Code, "+lang).AlignSelf(ui.Stretch).Background(t.Background).Border(1, t.Border).Radius(9).Clip().PaddingBottom(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Padding(4, 6, 4, 12).Children(func() {
			fonts.Monospace(ui.Text(c, lang).SingleLine().Shrink(1)).FontSize(12).TextColor(t.TextMuted)
			ui.Spacer(c)
			copy := b.CopyButton(c)
			if touch {
				copy.MinWidth(48).MinHeight(48).Center()
			}
		})
		if patch {
			fonts.Patch(c, b.Code())
		} else {
			b.Body(c)
		}
	})
}

// Preview never parses a file as Markdown. In particular, code fences in
// the file must not escape the preview or turn paths into clickable links.
func (fonts Typefaces) Preview(c *ui.Context, path, src string) {
	lang := editor.LanguageForText(path, src)
	if strings.HasSuffix(path, ".patch") || strings.HasSuffix(path, ".diff") || isPatch(src) {
		fonts.Patch(c, src)
		return
	}
	if lang == nil || lang.Tokenizer == nil {
		fonts.Monospace(ui.Text(c, src).Direction(ui.LeftToRight)).FontSize(fonts.CodeSize(c, 13)).LineHeight(1.55).TabSize(4).Selectable()
		return
	}
	theme := editor.DefaultTheme(c.Theme())
	var spans []ui.Span
	var state uint64
	var tokens []editor.Token
	for i, line := range strings.Split(src, "\n") {
		if i > 0 {
			spans = append(spans, ui.Span{Text: "\n"})
		}
		tokens, state = lang.Tokenizer.Tokenize(line, state, tokens[:0])
		start := 0
		for _, tok := range tokens {
			end := min(len(line), tok.End)
			if end > start {
				spans = append(spans, ui.Span{Text: line[start:end], Color: theme.TokenColor(tok.Kind)})
				start = end
			}
		}
		if start < len(line) {
			spans = append(spans, ui.Span{Text: line[start:]})
		}
	}
	fonts.Monospace(ui.RichText(c, spans...).Direction(ui.LeftToRight)).FontSize(fonts.CodeSize(c, 13)).LineHeight(1.55).TabSize(4).Selectable()
}

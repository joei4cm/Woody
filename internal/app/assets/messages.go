package assets

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func QuoteStrip(c *ui.Context, text string, color ui.Color) {
	if text == "" {
		return
	}
	ui.Row(c).Gap(9).AlignItems(ui.Stretch).Children(func() {
		ui.Box(c).Width(3).Radius(2).Background(color.Alpha(.55))
		ui.Text(c, text).FontSize(ReadingSize(c, 13)).LineHeight(1.35).TextColor(color).Tooltip(text).SingleLine().Shrink(1)
	})
}

// Literal multi-line output (logs, paths, prose) must retain its newlines.
var markdownMarks = regexp.MustCompile(`(?m)\x60|\*|__|~~|\]\(|^ {0,3}(#{1,6} |[-+>] |[0-9]+[.)] |---|\|)`)

// Short prose hugs its contents. Markdown blocks get a bounded reading
// column. Leave image loading unset so model output cannot fetch resources.
func (fonts Typefaces) Answer(c *ui.Context, text string, stream bool) {
	t := c.Theme()
	if isPatch(text) {
		fonts.Patch(c, text)
		return
	}
	if !markdownMarks.MatchString(text) {
		ui.Text(c, text).Font(c.Theme().Font).FontSize(proseSize(c)).LineHeight(1.52).TextColor(t.Text).Selectable()
		return
	}
	theme := markdown.Theme{
		Font: c.Theme().Font, CodeFont: fonts.Mono(), FontSize: proseSize(c), LineHeight: 1.52, CodeSize: .87 * fonts.codeScale(), InlineCodeSize: .9 * fonts.codeScale(), CodeLineHeight: 1.55, BlockSpacing: .55,
		Text: t.Text, Strong: t.Text, Muted: t.TextMuted, Link: t.Accent, QuoteBar: t.Accent, QuoteText: t.TextMuted,
		Code: t.Accent, CodeBackground: t.SurfacePressed, CodeBlockBackground: t.Background, CodeBlockBorder: t.Border, CodeBlockRadius: 9,
	}
	for i := range theme.Headings {
		theme.Headings[i] = markdown.HeadingStyle{Size: max(1.0, 1.24-float32(i)*.08), Weight: 650, Top: .6, Bottom: .35}
	}
	opts := markdown.Options{Theme: &theme, WrapCode: true, CodeBlock: fonts.codeBlock}
	if stream {
		markdown.Stream(c, text, &opts)
	} else {
		markdown.View(c, text, &opts)
	}
}

func proseSize(c *ui.Context) float32 {
	w, _ := c.Size()
	if w >= 960 && !c.Preferences().HighContrast {
		return ReadingSize(c, 14)
	}
	return ReadingSize(c, 15)
}

// Explicit font sizes bypass the theme's TextScale. Let reading surfaces
// reflow independently of toolbar geometry and the display's DPI.
func ReadingSize(c *ui.Context, base float32) float32 {
	return base * max(1, min(2, c.Preferences().TextScale))
}

// Chrome labels remain compact. Their complete names are exposed to AT.
func LabelSize(c *ui.Context, base float32) float32 {
	return min(base*1.25, ReadingSize(c, base))
}

// MarkdownTasks edits the source checklist while leaving fenced examples alone.
func (fonts Typefaces) MarkdownTasks(c *ui.Context, text *string) {
	lines := strings.Split(*text, "\n")
	start := 0
	fenced := false
	flush := func(end int) {
		if end > start {
			fonts.Answer(c, strings.Join(lines[start:end], "\n"), false)
		}
	}
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if fenced || len(line) < 7 || !(strings.HasPrefix(line, "- [ ] ") || strings.HasPrefix(line, "- [x] ") || strings.HasPrefix(line, "- [X] ")) {
			continue
		}
		flush(i)
		done := line[3] != ' '
		ui.Checkbox(c.Key(i), &done, line[6:])
		if done != (line[3] != ' ') {
			prefix := "- [ ] "
			if done {
				prefix = "- [x] "
			}
			lines[i] = prefix + line[6:]
			*text = strings.Join(lines, "\n")
		}
		start = i + 1
	}
	flush(len(lines))
}

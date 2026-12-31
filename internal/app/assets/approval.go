package assets

import (
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// ACP sends location hints followed by the tool arguments. Only summarize a
// literal replacement. Never infer an edit from the title, read the path, or
// use this presentation to decide whether an operation may run.
type replacement struct {
	path, before, after string
	all                 bool
}

func previewReplacement(input string) (replacement, bool) {
	var empty, e replacement
	locations, raw, ok := strings.Cut(input, "\n")
	if !ok || len(input) > 32<<10 || !utf8.ValidString(input) {
		return empty, false
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return empty, false
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return empty, false
		}
		v, err := d.Token()
		if err != nil {
			return empty, false
		}
		var dest *string
		switch key {
		case "path", "filePath", "file_path":
			dest = &e.path
			key = "path"
		case "old_string", "oldString":
			dest = &e.before
			key = "old"
		case "new_string", "newString":
			dest = &e.after
			key = "new"
		case "replace_all", "replaceAll":
			e.all, ok = v.(bool)
			if !ok {
				return empty, false
			}
			key = "all"
		default:
			return empty, false
		}
		k := key.(string)
		if seen[k] {
			return empty, false
		}
		seen[k] = true
		if dest != nil {
			value, ok := v.(string)
			if !ok || strings.IndexFunc(value, func(r rune) bool {
				return r == utf8.RuneError || unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\t'
			}) >= 0 {
				return empty, false
			}
			*dest = value
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return empty, false
	}
	if _, err := d.Token(); err != io.EOF {
		return empty, false
	}
	if strings.TrimSpace(e.path) == "" || strings.ContainsAny(e.path, "\n\t") || e.before == "" || !seen["new"] || e.before == e.after {
		return empty, false
	}
	// Bound layout under the one-second approval clock. Larger edits
	// keep the full input instead of showing a truncated replacement.
	if strings.Count(e.before, "\n")+strings.Count(e.after, "\n") > 256 {
		return empty, false
	}
	if locations != "null" && locations != "[]" {
		// Locations are marshalled locally by runner.ACP. Compare the whole
		// structure, including the number of paths, after decoding JSON escapes.
		var loc []json.RawMessage
		if json.Unmarshal([]byte(locations), &loc) != nil || len(loc) != 1 {
			return empty, false
		}
		quoted, ok := strings.CutPrefix(string(loc[0]), `{"Path":`)
		var path string
		if !ok || json.Unmarshal([]byte(strings.TrimSuffix(quoted, "}")), &path) != nil || path != e.path {
			return empty, false
		}
	}
	return e, true
}

// ToolInput only handles the already redacted display text. Keep the full
// original available even when the preview is recognized.
func (fonts Typefaces) ToolInput(c *ui.Context, id, kind, input string, touch bool) {
	t := c.Theme()
	raw := func() {
		fonts.Monospace(ui.Text(c, input).Direction(ui.LeftToRight)).FontSize(fonts.CodeSize(c, 13)).Selectable()
	}
	if kind == "diff" && strings.HasPrefix(input, "diff --git ") {
		fonts.Patch(c, input)
		return
	}
	if kind != "edit" {
		raw()
		return
	}
	e, ok := previewReplacement(input)
	if !ok {
		raw()
		return
	}
	ui.Column(c).Key(id).Gap(6).Children(func() {
		fonts.Monospace(ui.Text(c, e.path).Direction(ui.LeftToRight)).FontSize(fonts.CodeSize(c, 13)).FontWeight(550).Selectable()
		if e.all {
			ui.Text(c, locale.T(c, "替换全部匹配项")).FontSize(13).FontWeight(600).TextColor(t.Warning)
		}
		ui.Column(c).Radius(6).Clip().Children(func() {
			// A replacement is a fragment, so don't invent file line numbers.
			var rows []PatchLine
			for _, part := range []struct {
				prefix byte
				text   string
			}{{'-', e.before}, {'+', e.after}} {
				if part.text == "" {
					continue
				}
				for line := range strings.SplitSeq(part.text, "\n") {
					rows = append(rows, PatchLine{Kind: part.prefix, Text: string(part.prefix) + " " + line})
				}
			}
			fonts.patchRows(c, rows, nil)
		})
		label := locale.T(c, "JSON 参数")
		height := float32(28)
		if touch {
			height = 48
		}
		b := Control(c).Label(label).AlignSelf(ui.Start).MinHeight(height).AlignItems(ui.Center).Gap(6).Radius(6)
		open := ui.Local(b, "arguments", func() bool { return false })
		if b.Clicked() {
			*open = !*open
		}
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.AccessSelected(*open).Children(func() {
			angle := float32(0)
			if *open {
				angle = 90
			}
			if !c.Preferences().ReduceMotion {
				angle = b.Animate("turn", angle, ChangeTime)
			}
			Inline(c, nextChange).Rotate(angle).TextColor(t.TextMuted)
			ui.Text(c, label).FontSize(13).TextColor(t.TextMuted).Shrink(1)
		})
		if *open {
			raw()
		}
	})
}

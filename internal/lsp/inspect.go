package lsp

import (
	"bytes"

	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }
func ident(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '$'
}

// LSP defaults to UTF-16. A line alone cannot disambiguate two occurrences.
func locate(data []byte, q string, line int) (position, bool) {
	if line < 1 || q == "" || len(q) > 200 || strings.IndexFunc(q, func(r rune) bool { return !ident(r) }) >= 0 {
		return position{}, false
	}
	lines := bytes.Split(data, []byte{'\n'})
	if len(lines) < line {
		return position{}, false
	}
	src := string(lines[line-1])
	col, hit := 0, -1
	prev := false
	for off, r := range src {
		if !prev && strings.HasPrefix(src[off:], q) {
			rest := src[off+len(q):]
			if rest == "" || !ident(firstRune(rest)) {
				if hit >= 0 {
					return position{}, false
				}
				hit = col
			}
		}
		prev = ident(r)
		col += utf16.RuneLen(r)
	}
	return position{line - 1, hit}, hit >= 0
}

type span struct{ Start *position }
type location struct {
	URI                  string
	Range                span
	TargetURI            string
	TargetSelectionRange span
}
type diagnostic struct {
	Range    span
	Severity int
}

func (p *position) valid(lines [][]byte) bool {
	if p == nil || p.Line < 0 || p.Line >= len(lines) || p.Character < 0 {
		return false
	}
	col := 0
	for _, r := range string(lines[p.Line]) {
		if col == p.Character {
			return true
		}
		col += utf16.RuneLen(r)
	}
	return p.Character == col
}

func (c *client) diagnostics(name string, data []byte) (string, error) {
	for !c.received {
		if _, e := c.next(); e != nil {
			return "", e
		}
	}
	var b strings.Builder
	lines := bytes.Split(data, []byte{'\n'})
	b.WriteString("Published diagnostics (snapshot only, not a build):\n")
	for i, d := range c.published {
		if i >= 32 {
			b.WriteString("… truncated\n")
			break
		}
		p := d.Range.Start
		if !p.valid(lines) {
			continue
		}
		severity := "diagnostic"
		if d.Severity >= 1 && d.Severity <= 4 {
			severity = []string{"", "error", "warning", "info", "hint"}[d.Severity]
		}
		fmt.Fprintf(&b, "%s %s:%d:%d\n", severity, name, p.Line+1, p.Character+1)
	}
	if len(c.published) == 0 {
		b.WriteString("No diagnostics in this publication.")
	}
	return b.String(), nil
}

func locations(raw json.RawMessage, uris map[string]string, files map[string][]byte) ([]string, error) {
	var list []location

	if len(raw) > 0 && raw[0] == '{' {
		var item location
		if json.Unmarshal(raw, &item) != nil {
			return nil, invalid
		}
		list = []location{item}
	} else if json.Unmarshal(raw, &list) != nil {
		return nil, invalid
	}
	lines := map[string][][]byte{}
	var result []string
	for i, item := range list {
		if i >= 256 {
			break
		}
		uri, p := item.URI, item.Range.Start
		if item.TargetURI != "" {
			uri, p = item.TargetURI, item.TargetSelectionRange.Start
		}
		name, ok := uris[uriKey(uri)]
		if !ok {
			continue
		}
		if lines[name] == nil {
			lines[name] = bytes.Split(files[name], []byte{'\n'})
		}
		if p.valid(lines[name]) {
			result = append(result, fmt.Sprintf("%s:%d:%d", name, p.Line+1, p.Character+1))
		}
	}
	slices.Sort(result)
	return slices.Compact(result), nil
}

func (c *client) inspect(pos position, uris map[string]string, files map[string][]byte) (string, error) {
	params := object{"textDocument": object{"uri": c.uri}, "position": pos}
	raw, err := c.request("textDocument/definition", params)
	if err != nil {
		return "", err
	}
	defs, err := locations(raw, uris, files)
	if err != nil {
		return "", err
	}
	if len(defs) == 0 {
		return "No verified definition in scope. Use search_code and read_file.", nil
	}
	var b strings.Builder
	for _, def := range defs {
		fmt.Fprintln(&b, "def", def)
	}
	params["context"] = object{"includeDeclaration": true}
	raw, err = c.request("textDocument/references", params)
	if err != nil {
		return b.String() + "References unavailable.", nil
	}
	refs, err := locations(raw, uris, files)
	if err != nil {
		return "", err
	}
	for _, ref := range refs {
		if !slices.Contains(defs, ref) {
			fmt.Fprintln(&b, "ref", ref)
		}
	}
	return b.String(), nil
}

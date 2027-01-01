package app

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"woody/internal/arena"
)

// Match an exact set of fields, rejecting duplicates, missing values, null,
// aliases and trailing content. In particular, a missing "new" is not a
// request to delete the matched text. Only nested edit objects are accepted.
func exactObject(text string, fields ...string) bool {
	if len(text) > arenaInput || !utf8.ValidString(text) {
		return false
	}
	d := json.NewDecoder(strings.NewReader(text))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	keys := make(map[string]bool, len(fields))
	for _, k := range fields {
		keys[k] = true
	}
	for d.More() {
		name, e := d.Token()
		k, ok := name.(string)
		if e != nil || !ok || !keys[k] {
			return false
		}
		delete(keys, k)
		var raw json.RawMessage
		if d.Decode(&raw) != nil || string(raw) == "null" {
			return false
		}
		if k == "edits" {
			var batch []json.RawMessage
			if json.Unmarshal(raw, &batch) != nil || len(batch) == 0 || len(batch) > 16 {
				return false
			}
			for _, item := range batch {
				if !exactObject(string(item), "path", "old", "new") {
					return false
				}
			}
		}
	}
	last, e := d.Token()
	return e == nil && last == json.Delim('}') && len(keys) == 0 && d.Decode(new(any)) == io.EOF
}

func parseAction(text string) (arena.ToolAction, error) {
	var a arena.ToolAction
	if len(text) <= arenaInput && json.Unmarshal([]byte(text), &a) == nil && scrub(text) == text {
		switch a.Tool {
		case "search":
			if exactObject(text, "tool", "query") && strings.TrimSpace(a.Query) != "" && len(a.Query) <= 160 && strings.IndexFunc(a.Query, unicode.IsControl) < 0 {
				return a, nil
			}
		case "read":
			if exactObject(text, "tool", "path") && a.Path != "" {
				return a, nil
			}
		case "edit":
			if exactObject(text, "tool", "edits") {
				return a, nil
			}
		case "test":
			if exactObject(text, "tool") {
				return a, nil
			}
		}
	}
	return arena.ToolAction{}, errors.New(badAgentTool)
}

type trialVerdict struct {
	Quality  int
	Approve  bool
	Findings []string
}

func parseVerdict(text string) (trialVerdict, error) {
	var v trialVerdict
	bad := errors.New(badVerdict)
	if !exactObject(text, "quality", "approve", "findings") || json.Unmarshal([]byte(text), &v) != nil || v.Quality < 0 || v.Quality > 100 || len(v.Findings) == 0 || len(v.Findings) > 4 {
		return trialVerdict{}, bad
	}
	for _, s := range v.Findings {
		if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 320 || scrub(s) != s || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }) >= 0 {
			return trialVerdict{}, bad
		}
	}
	return v, nil
}

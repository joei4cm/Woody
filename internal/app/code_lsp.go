package app

import (
	"context"
	"strings"

	"woody/internal/lsp"
	"woody/internal/provider"
	"woody/internal/semantic"
)

type symbolAt struct {
	path, identifier string
	line             int
}

const lexicalFallback = "Language server unavailable. Use search_code and read_file. Text hits are unverified."

func languageSummary() (configured, lexical string) {
	var enabled, disabled []string
	for _, l := range []lsp.Language{lsp.TypeScript, lsp.Python, lsp.Rust} {
		if l.Configured() {
			enabled = append(enabled, string(l))
		} else {
			disabled = append(disabled, string(l))
		}
	}
	return strings.Join(enabled, " · "), strings.Join(disabled, " · ")
}

// Pass only filtered snapshot bytes, never the original repository path.
// A codeView is immutable and discarded after each repair.
func (v *codeView) externalSymbol(ctx context.Context, a provider.Action) (string, error) {
	lang := lsp.For(a.Path)
	key := symbolAt{path: a.Path}
	if a.Name == "inspect_symbol" {
		if a.Query == "" || len(a.Query) > 200 || a.Line < 1 {
			return "", outsideCode
		}
		key.identifier, key.line = a.Query, a.Line
	}
	if !lang.Configured() {
		return lexicalFallback, nil
	}
	if result, ok := v.answers[key]; ok {
		return result, nil
	}
	if len(v.answers) >= 6 {
		return "Snapshot query limit reached. Use search_code and read_file.", nil
	}
	if v.answers == nil {
		v.answers = make(map[symbolAt]string)
	}
	// Always include the requested file, even late in a large snapshot.
	target := v.base.Files[a.Path].Content
	files := map[string][]byte{a.Path: target}
	total := len(target)
	for _, p := range v.paths {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if len(files) >= semantic.MaxFiles {
			break
		}
		if p == a.Path || lsp.For(p) != lang {
			continue
		}
		data := v.base.Files[p].Content
		if total+len(data) > semantic.MaxBytes {
			continue
		}
		if _, safe := v.source(p); !safe {
			continue
		}
		total += len(data)
		files[p] = data
	}
	result, err := lsp.Query(ctx, files, a.Path, key.identifier, key.line)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		result = lexicalFallback
	}
	result = limited(result, 5400)
	v.answers[key] = result
	return result, nil
}

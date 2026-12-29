package assets

import (
	"fmt"
	"strconv"
	"strings"
)

// Query matches all words, even when they occur in different fields.
type Query []string

func SearchTerms(text string) Query {
	terms := strings.Fields(strings.ToLower(text))
	// Keep "PR #42" together so an unrelated PR on issue #42 won't match.
	out := terms[:0]
	for _, term := range terms {
		if len(out) > 0 && strings.HasPrefix(term, "#") && (out[len(out)-1] == "pr" || out[len(out)-1] == "issue") {
			out[len(out)-1] += " " + term
		} else {
			out = append(out, term)
		}
	}
	return out
}

func (q Query) Matches(fields ...string) bool {
	if len(q) == 0 {
		return true
	}
	text := strings.ToLower(strings.Join(fields, " "))
	for _, term := range q {
		if termIndex(text, term) < 0 {
			return false
		}
	}
	return true
}

// Keep reference boundaries identical in search and highlighted excerpts.
func termIndex(text, term string) int {
	_, num, ok := strings.Cut(term, "#")
	if _, err := strconv.Atoi(num); !ok || err != nil {
		return strings.Index(text, term)
	}
	for pos := 0; pos < len(text); {
		i := strings.Index(text[pos:], term)
		if i < 0 {
			return -1
		}
		i += pos
		pos = i + len(term)
		if pos == len(text) || text[pos] < '0' || text[pos] > '9' {
			return i
		}
	}
	return -1
}

func TaskRefs(issue, pull int) string {
	var refs []string
	if issue > 0 {
		refs = append(refs, fmt.Sprintf("Issue #%d", issue))
	}
	if pull > 0 {
		refs = append(refs, fmt.Sprintf("PR #%d", pull))
	}
	return strings.Join(refs, " · ")
}

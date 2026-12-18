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
		if _, number, ok := strings.Cut(term, "#"); ok {
			if _, err := strconv.Atoi(number); err == nil {
				// A numeric reference ends at the next non-digit.
				rest := text
				for {
					_, tail, found := strings.Cut(rest, term)
					if !found {
						return false
					}
					if tail == "" || tail[0] < '0' || tail[0] > '9' {
						break
					}
					rest = tail
				}
				continue
			}
		}
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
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

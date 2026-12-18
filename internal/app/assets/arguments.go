package assets

import (
	"encoding/json"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Use the input element as the cache key so an animated page does not
// parse unchanged tool arguments on every frame.
func ValidArguments(e ui.Element, args string) bool {
	type memo struct {
		text  string
		valid bool
	}
	s := ui.Local(e, "arguments", func() memo { return memo{} })
	if s.text != args {
		s.text = args
		s.valid = len(args) <= 32000 && strings.HasPrefix(strings.TrimSpace(args), "{") && json.Valid([]byte(args))
	}
	return s.valid
}

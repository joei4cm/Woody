package baseline

import (
	"strings"
	"testing"
)

func TestSelectChange(t *testing.T) {
	mid := strings.Repeat("unchanged\n", 12)
	for _, pair := range [][2]string{{"first\n", "replacement\n"}, {"", "insert\n"}, {"deleted\n", ""}} {
		old := pair[0] + mid + "old"
		current := pair[1] + mid + "new"
		snap := func(data string) Baseline { return Baseline{Files: map[string]File{"a": {Content: []byte(data)}}} }
		base, exit := snap(old), snap(current)
		for i, want := range []string{pair[1] + mid + "old", pair[0] + mid + "new"} {
			for _, accept := range []bool{true, false} {
				h := i
				if !accept {
					h = 1 - i
				}
				got, err := SelectChange(base, exit, "a", h, accept)
				if err != nil || string(got.Files["a"].Content) != want {
					t.Fatalf("hunk=%d accept=%v: %v %q", h, accept, err, got.Files["a"].Content)
				}
			}
		}
		if string(base.Files["a"].Content) != old || string(exit.Files["a"].Content) != current {
			t.Fatal("mutated checkpoint")
		}
	}
}

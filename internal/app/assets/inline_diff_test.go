package assets

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestInlinePatch(t *testing.T) {
	rows := PatchLines([]string{"-return 值 + 60", "-return '🐎'", "+return 值 + 80", "+return '🐴'"})
	theme := &ui.Theme{Success: ui.Hex("#007755"), Danger: ui.Hex("#BB4455")}
	for i, mark := range []string{"6", "🐎", "8", "🐴"} {
		for _, marker := range []bool{true, false} {
			spans := InlinePatch(rows, i, marker, theme)
			var got, focus string
			for _, s := range spans {
				if !utf8.ValidString(s.Text) {
					t.Fatal("split utf8", s.Text)
				}
				got += s.Text
				if s.Background != (ui.Color{}) {
					focus += s.Text
				}
			}
			want := rows[i].Text
			if !marker {
				want = want[1:]
			}
			if got != want || focus != mark {
				t.Fatalf("%q %q expected %q %q", got, focus, want, mark)
			}
		}
	}
	for _, lines := range [][]string{{"-item 1", "+item 2", "+item 3"}, {"-a👩‍💻", "+a👩‍🔧"}, {"-a" + strings.Repeat("x", 2300), "+ab"}, {"--- a/a.go", "+++ b/a.go"}} {
		rows := PatchLines(lines)
		for i := range rows {
			if InlinePatch(rows, i, true, theme) != nil {
				t.Fatal("unreliable inline diff", i)
			}
		}
	}
}

func TestSplitCoordinates(t *testing.T) {
	lines := PatchLines([]string{"@@ -1,4 +1,5 @@", " a", "-old", "+new", "+more", " b", "-gone", "+next"})
	pairs := PairRows(lines)
	if len(pairs) != 6 || pairs[2] != (Pair{2, 3}) || pairs[3] != (Pair{-1, 4}) || pairs[5] != (Pair{6, 7}) {
		t.Fatal(pairs)
	}
	for i := range lines {
		p := pairs[PairIndex(pairs, i)]
		if p.Old != i && p.New != i {
			t.Fatal("lost source row", i)
		}
	}
}

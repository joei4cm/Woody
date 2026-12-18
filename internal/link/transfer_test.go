package link

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDiffPage(t *testing.T) {
	for _, s := range []string{"", strings.Repeat("x", 32<<10), strings.Repeat("a", 32767) + strings.Repeat("中文🌱", 10000)} {
		var got strings.Builder
		if head, n := DiffPage(s, 0); head != "" || n < 1 {
			t.Fatal("invalid page")
		}
		_, n := DiffPage(s, 1)
		for i := 1; i <= n; i++ {
			part, pages := DiffPage(s, i)
			if pages != n || !utf8.ValidString(part) || len(part) > (32<<10)+3 {
				t.Fatal("invalid page boundary", i)
			}
			got.WriteString(part)
		}
		if tail, _ := DiffPage(s, n+1); tail != "" || got.String() != s {
			t.Fatal("corrupted diff")
		}
	}
}

package assets

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestOutlineIndex(t *testing.T) {
	var idx outlineIndex
	rows := []OutlineRow{{Question: "发布", Answer: "PR #42", Speaker: "Kai", Start: 1, End: 2}, {Question: "PR #420", Answer: "review", Start: 3, End: 4}}
	if a := idx.filter(rows, "PR #42"); len(a) != 1 || a[0] != 0 {
		t.Fatal(a)
	}
	updated := append([]OutlineRow(nil), rows...)
	updated[0].Answer = "removed"
	if len(idx.filter(updated, "PR #42")) != 0 {
		t.Fatal("kept stale answer after refresh")
	}
	if a := idx.filter(rows, "Kai 发布"); len(a) != 1 {
		t.Fatal("cannot combine author with question")
	}
	if s := excerpt(strings.Repeat("山河", 5000)); !utf8.ValidString(s) || len(s) > 640 {
		t.Fatal("unbounded preview")
	}
}
func TestOutlineKeyboard(t *testing.T) {
	var s Outline
	var point ReadingPoint
	s.Toggle()
	tt := ui.NewTester(func(c *ui.Context) {
		if s.Open {
			s.View(c, []OutlineRow{{Question: "交付时间", Answer: "Friday", Start: 1, End: 2}}, &point, 16, false)
		}
	}, 620, 420)
	tt.Frame()
	tt.Frame()
	tt.Type("friday")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.Open || point.Jump != 2 {
		t.Fatal("enter should reveal matching reply", s.Open, point.Jump)
	}
}

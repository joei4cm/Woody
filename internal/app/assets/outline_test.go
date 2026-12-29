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

func TestOutlineMatchExcerptAndContentFilters(t *testing.T) {
	rows := []OutlineRow{
		{Question: "提问", Answer: "~~~go\n" + strings.Repeat("界K", 500) + "PR #420 " + strings.Repeat("x", 700) + "PR #42: target\n~~~", Start: 1, End: 2},
		{Question: "图片", Media: true, Start: 3, End: 4},
	}
	var idx outlineIndex
	if len(idx.selectRows(rows, "pr #42", codeTurns)) != 1 {
		t.Fatal("no code match")
	}
	_, line := idx.snippet(0)
	if !strings.Contains(line, "PR #42: target") || !utf8.ValidString(line) || len(line) > 650 {
		t.Fatal(line)
	}
	rows[0].Answer = "removed"
	if len(idx.selectRows(rows, "", codeTurns)) != 0 {
		t.Fatal("stale match")
	}
	if list := idx.selectRows(rows, "", fileTurns); len(list) != 1 || list[0] != 1 {
		t.Fatal(list)
	}
}
func TestOutlineFilterAndReadingRail(t *testing.T) {
	var s Outline
	p := ReadingPoint{Visible: 2}
	rows := []OutlineRow{{Question: "first", Start: 1, End: 2}, {Question: "build", Answer: "~~~sh\nmake test\n~~~", Start: 3, End: 4}, {Question: "clip", Media: true, Start: 5, End: 6}}
	tt := ui.NewTester(func(c *ui.Context) {
		if s.Open {
			s.View(c, rows, &p, 12, true)
		} else {
			ReadingRail(c, &p, TurnStarts(3), true)
		}
	}, 340, 520)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	tt.Frame()
	click := func(key string) {
		t.Helper()
		if err := tt.Click(key); err != nil {
			t.Fatal(key, err, tt.Texts())
		}
		tt.Frame()
		tt.Frame()
	}
	click("下一轮")
	if p.Jump != 3 {
		t.Fatal(p.Jump)
	}
	s.Toggle()
	tt.Frame()
	tt.Frame()
	click("文件与媒体")
	if _, ok := tt.Access("02 · build"); ok {
		t.Fatal("wrong filter")
	}
	click("代码片段")
	click("02 · build")
	if s.Open || p.Jump != 4 {
		t.Fatal("did not jump to code", p.Jump)
	}
}

package companion

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func reviewFixture() (*Model, *host) {
	m, h, _ := pairedTask()
	h.view.State = "reviewing"
	h.view.CanConfirm = false
	h.view.Tests = "failed"
	w := h.view.Work
	w.CurrentTask = "a"
	w.SupportsPositions = true
	w.Review = &link.Review{Round: 1, Pages: 1, PatchID: "first", Files: []string{"a.ts", "b.ts"}, Output: strings.Repeat("logs\n", 10), Diff: "--- a/a.ts\n+++ b/a.ts\n@@ -1 +1 @@\n-old\n+new\n--- a/b.ts\n+++ b/b.ts\n@@ -3 +3 @@\n-10\n+20", Changes: []link.ChangePoint{{File: 0, Line: 1, Page: 1, Row: 5, Added: 1, Removed: 1}, {File: 1, Line: 3, Page: 1, Row: 10, Added: 1, Removed: 1, Trace: true}}}
	return m, h
}

func TestReviewMapMobile(t *testing.T) {
	m, h := reviewFixture()
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	h.file, h.hunk = "a.ts", "1"
	click("定位测试输出中的行")
	if h.changes.index != 1 || h.file != "" || h.pending != nil || h.busy || h.jumpPatch != nil {
		t.Fatal("stale file action or jump")
	}
	h.feedback = "keep this"
	click("代码引用")
	if !strings.Contains(h.changes.citation, "b.ts") || h.feedback != "keep this" || h.withLog || h.pending != nil {
		t.Fatal(h.changes)
	}
	click("继续修改")
	if h.pending == nil || h.pending.Quote != h.changes.citation || h.pending.Mode != "" || h.pending.Text != "keep this" || h.busy {
		t.Fatal(h.pending)
	}
	v := h.view
	b := *v.Work
	r := *b.Review
	r.PatchID = "changed"
	b.Review = &r
	b.Revision = "other"
	v.Work = &b
	h.withLog = true
	h.syncDesk(v)
	if h.pending != nil || h.withLog || h.changes.citation != "" || h.feedback != "" {
		t.Fatal("stale citation or log consent")
	}
}
func TestReviewMapQuoteRequiresVisiblePage(t *testing.T) {
	m, h := reviewFixture()
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	tt.Frame()
	h.view.Work.Review.Changes[0].Page = 2
	tt.Frame()
	_ = tt.Click("代码引用")
	tt.Frame()
	if h.changes.citation != "" || h.pending != nil {
		t.Fatal("quoted another page")
	}
}

func TestReviewMapLanguages(t *testing.T) {
	m, _ := reviewFixture()
	tt := ui.NewTester(m.View, 320, 660)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, TextScale: 1.5, ReduceMotion: true})
	for _, tag := range locale.Tags() {
		tt.SetLocale(tag)
		if tag == "ar" {
			tt.SetDirection(ui.RightToLeft)
		} else {
			tt.SetDirection(ui.LeftToRight)
		}
		tt.Frame()
		tt.Frame()
		for _, name := range []string{"上一处改动", "下一处改动", "定位测试输出中的行", "代码引用"} {
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, name))
			r := b.Bounds
			if !ok || b.Offscreen || r.W < 48 || r.H < 48 || r.X < 0 || r.X+r.W > 321 {
				t.Errorf("%s %s %v", tag, name, r)
			}
		}
	}
}

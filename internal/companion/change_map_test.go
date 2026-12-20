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

func TestReviewTargetFollowsLocation(t *testing.T) {
	m, h := reviewFixture()
	h.view.Work.Review.Hunks = map[string][]string{"b.ts": {"@@ -3 +3 @@"}}
	tt := ui.NewTester(m.View, 390, 844)
	tt.Frame()
	for _, label := range []string{"定位测试输出中的行", "按文件或差异块处理", "撤销所选"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	if h.pending == nil || h.pending.Target != "b.ts" || h.pending.Hunk != 0 || h.busy {
		t.Fatalf("wrong target %+v", h.pending)
	}
}

func TestStudioMobileReview(t *testing.T) {
	for _, width := range []int{340, 850} {
		for _, adopt := range []bool{true, false} {
			m, h := reviewFixture()
			w := h.view.Work
			r := w.Review
			w.Members = []link.Member{{ID: "qa", Name: "Reviewer", Model: "test"}}
			r.CanInspect = true
			r.Reviewers = []string{"qa"}
			r.Inspection = &link.Inspection{Name: "Reviewer", Findings: []link.Finding{{File: "b.ts", Line: 3, Page: 1, PageRow: 10, Severity: "high", Reason: "Check totals", Fix: "Recalculate"}}}
			w.Timeline = []link.TimelineItem{{Name: "规划中", Status: "done", At: 1700000000000}}
			tt := ui.NewTester(m.View, width, 844)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.Frame()
			tt.Frame()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
			}
			click("工作时间线")
			if !h.timelineOpen {
				t.Fatal("hidden timeline")
			}
			click("工作时间线")
			if width >= 760 {
				click("并排差异")
				if !h.changes.split {
					t.Fatal("unavailable split diff")
				}
			}
			click("独立复核")
			if adopt {
				click("加入修改意见")
				if !strings.Contains(h.feedback, "Recalculate") || h.busy || h.pending != nil || h.withLog {
					t.Fatal("unexpected send")
				}
				continue
			}
			click("复核差异与风险")
			if h.pending == nil || h.pending.Kind != "inspectReview" || h.pending.Target != "qa" || h.busy {
				t.Fatal("missing inspection confirmation")
			}
		}
	}
}

func TestStudioHunkStart(t *testing.T) {
	points := []link.ChangePoint{{StartPage: 1, StartRow: 3, Page: 1, Row: 8}, {StartPage: 1, StartRow: 15, Page: 2, Row: 2}}
	if changeAt(points, 1, 16) != 1 || changeAt(points, 1, 7) != 0 {
		t.Fatal("misplaced finding")
	}
}

func TestStudioPhoneInlineCitation(t *testing.T) {
	m, h := reviewFixture()
	tt := ui.NewTester(m.View, 340, 844)
	tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
	tt.Frame()
	for _, label := range []string{"定位测试输出中的行", "代码引用 · b.ts · 新文件第 3 行"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	if h.changes.index != 1 || h.changes.citation != "b.ts · 新文件第 3 行" {
		t.Fatal(h.changes)
	}
}

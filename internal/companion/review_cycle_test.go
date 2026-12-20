package companion

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestReviewHeaderActions(t *testing.T) {
	for _, tc := range []struct{ label, tests, kind string }{
		{"重新验证", "failed", "retest"},
		{"保存审查", "passed", "save"},
		{"停止验证", "running", "stopTest"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			m, h := reviewFixture()
			h.view.Tests = tc.tests
			h.view.Work.Review.CanRetest = true
			tt := ui.NewTester(m.View, 320, 660)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.Frame()
			tt.Frame()
			b, ok := tt.AccessByRole(ui.RoleButton, tc.label)
			if !ok || b.Offscreen || b.Bounds.H < 48 || b.Bounds.W < 48 || b.Bounds.X+b.Bounds.W > 320 {
				t.Fatalf("%s: %v", tc.label, b.Bounds)
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if h.pending == nil || h.pending.Kind != tc.kind || h.busy {
				t.Fatalf("expected confirmation for %s, got %+v", tc.kind, h.pending)
			}
		})
	}
}

func TestReviewCyclePhone(t *testing.T) {
	for _, tag := range locale.Tags() {
		t.Run(tag, func(t *testing.T) {
			m, h := reviewFixture()
			w := h.view.Work
			w.Members = []link.Member{{ID: "qa", Name: "Mira", Model: "review"}}
			r := w.Review
			r.CanLoop, r.CanInspect = true, true
			r.Reviewers = []string{"qa"}
			tt := ui.NewTester(m.View, 320, 660)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.SetLocale(tag)
			tt.Frame()
			tt.Frame()
			click := func(key string) {
				t.Helper()
				name := locale.Text(tag, key)
				b, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok || b.Offscreen || b.Bounds.H < 48 || b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 321 {
					t.Fatalf("%s %v", key, b.Bounds)
				}
				if err := tt.Click(name); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
			}
			click("独立复核")
			click("自动返修")
			if h.pending == nil || h.pending.Target != "qa" || h.pending.Kind != "reviewLoop" || h.busy {
				t.Fatal("no confirmation")
			}
			click("取消")
			w.Members = append(w.Members, link.Member{ID: "check", Name: "Bo", Model: "second"})
			r.Reviewers = append(r.Reviewers, "check")
			h.secondReviewer = "check"
			r.TeamRepair = true
			click("独立复核")
			click("自动返修")
			if h.pending == nil || len(h.pending.Members) != 1 || h.pending.Members[0] != "check" || h.pending.Target != "qa" {
				t.Fatal("lost second reviewer")
			}
			click("取消")
			r.Inspection = &link.Inspection{RetryID: "bound-to-report", Name: "Mira · Bo", Partial: true, Batches: 3, Readers: 2, Completed: 2, Progress: []link.ReaderProgress{{Name: "Mira", Done: 7}, {Name: "Bo", Done: 5, Failed: 2}}}
			tt.Frame()
			tt.Frame()
			click("独立复核")
			click("重试失败批次")
			if h.pending == nil || h.pending.Kind != "retryInspection" || h.pending.Target != "bound-to-report" || h.busy {
				t.Fatal("missing explicit retry confirmation")
			}
			click("取消")
			r.Inspection = nil
			w.Loop = &link.RepairLoop{Active: true, Stage: "inspect", CheckOnly: true, Reviewer: "Bo"}
			tt.Frame()
			tt.Frame()
			if h.taskStateLabel() != "独立复核" {
				t.Fatal("implied test or write access")
			}
			click("停止复核")
			if h.pending == nil || h.pending.Kind != "stopLoop" {
				t.Fatal("missing retry stop")
			}
			click("取消")
			w.Loop = &link.RepairLoop{Active: true, Writer: "Lin", Reviewer: "Mira", Stage: "review", Round: 1}
			tt.Frame()
			tt.Frame()
			if h.attention() || h.taskStateLabel() != "自动返修" {
				t.Fatal("asked for acceptance during repair")
			}
			click("停止返修")
			if h.pending == nil || h.pending.Kind != "stopLoop" || h.busy {
				t.Fatal("cannot stop")
			}
			click("取消")
			r.History = &link.Inspection{Name: "Mira · Bo", Historical: true, Total: 677, Covered: 677, Batches: 3, Readers: 2, Completed: 3}
			w.Loop = &link.RepairLoop{Pending: true, CanRecheck: true, Reason: "验证未通过，已暂停返修", Writer: "Lin", Reviewer: "Mira", Round: 1, Issues: []link.ReviewIssue{{ID: 1, First: 1, Last: 1, Open: true}}}
			tt.Frame()
			tt.Frame()
			if h.taskStateLabel() != "待复核" {
				t.Fatal("asked for acceptance before verification")
			}
			click("独立复核")
			if !h.reviewerOpen {
				t.Fatal("missing history shortcut")
			}
			click("关闭")
			click("复测并复核")
			if h.pending == nil || h.pending.Kind != "recheckLoop" || h.busy {
				t.Fatal("missing explicit check consent")
			}
		})
	}
}

func TestRepairDraftDoesNotSubmit(t *testing.T) {
	for _, tag := range locale.Tags() {
		t.Run(tag, func(t *testing.T) {
			m, h := reviewFixture()
			h.withLog = true
			tt := ui.NewTester(m.View, 320, 670)
			tt.SetLocale(tag)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.Frame()
			tt.Frame()
			label := locale.Text(tag, "起草返修")
			b, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok || b.Offscreen || b.Bounds.H < 48 || b.Bounds.X+b.Bounds.W > 320 {
				t.Fatalf("unreachable repair %v", b.Bounds)
			}
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if h.feedback == "" || h.pending != nil || h.busy || h.withLog {
				t.Fatal("draft not isolated from execution")
			}
		})
	}
}

func TestCollaborationFooter(t *testing.T) {
	for _, size := range [][2]int{{320, 660}, {960, 740}} {
		for _, tag := range []string{"zh-Hans", "en", "de", "ar"} {
			m, h, _ := pairedTask()
			h.tab = collab
			h.view.Work.Groups = []link.Group{{ID: "g", Name: "Team", Members: []string{"dev"}}}
			h.view.Work.Group = "g"
			h.view.Work.Members = []link.Member{{Name: "dev", ID: "dev", Reader: true, Writer: true}}
			h.goal = "test plan"
			h.parts = []link.Part{{Kind: "实现", Member: "dev", Goal: "a", Scope: "src"}, {Kind: "复核", Member: "dev", Goal: "b", After: []int{0}}}
			tt := ui.NewTester(m.View, size[0], size[1])
			tt.SetLocale(tag)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			tt.Frame()
			tt.Frame()
			b, ok := tt.AccessByRole(ui.RoleButton, locale.Text(tag, "核对协作计划"))
			if !ok || b.Offscreen || b.Bounds.H < 48 || b.Bounds.X+b.Bounds.W > float32(size[0]) || b.Bounds.Y+b.Bounds.H > float32(size[1]) {
				t.Errorf("%s %v: unreachable plan %v", tag, size, b.Bounds)
			}
		}
	}
}

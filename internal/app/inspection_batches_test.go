package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"woody/internal/core"
	"woody/internal/link"
)

func TestInspectionBatches(t *testing.T) {
	var b strings.Builder
	files := []string{"a.go", "b.go", "c.go"}
	for _, name := range files {
		fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n@@ -1,0 +1,680 @@\n", name, name)
		for i := 1; i <= 680; i++ {
			fmt.Fprintf(&b, "+var item%d = %d\n", i, i)
		}
	}
	r := &core.Review{Files: files, Diff: b.String()}
	plan := inspectionBatches(r, "", nil)
	if plan.partial || len(plan.inputs) < 4 || plan.total != 2040 {
		t.Fatalf("unexpected batches %d lines %d partial %t", len(plan.inputs), plan.total, plan.partial)
	}
	seen := map[string]bool{}
	for _, in := range plan.inputs {
		if len(in.text) > inspectionBudget || len(in.refs) > 512 || !strings.Contains(in.text, "[1] ") {
			t.Fatal("batch over budget")
		}
		for _, ref := range in.refs {
			key := fmt.Sprint(ref.File, ref.Line)
			if seen[key] || ref.Line < 1 || ref.Line > 680 {
				t.Fatal("duplicated or misbound", key)
			}
			seen[key] = true
		}
	}
	if len(seen) != 2040 {
		t.Fatal("missing evidence")
	}
	r.Diff = strings.Replace(r.Diff, "+var item2 = 2", "+"+strings.Repeat("x", inspectionBudget), 1)
	if p := inspectionBatches(r, "", nil); !p.partial || len(p.missing) == 0 {
		t.Fatal("oversized line silently dropped")
	}
}

func TestReviewArchiveReadOnly(t *testing.T) {
	m := savedReviewModel(t)
	v := m.session.Live()
	m.inspection = &inspectionRun{session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff, round: v.Review.Round, finished: time.Now(), view: link.Inspection{Name: "QA", Batches: 1, Total: 2, Covered: 2, Completed: 1, Findings: []link.Finding{{File: "add.go", Line: 5, Row: 7, Page: 1, Reason: "boundary", Severity: "high"}}}}
	m.cycle = &repairCycle{session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff, reviewRound: v.Review.Round, reader: speaker{id: "private-binding"}, view: link.RepairLoop{Reviewer: "QA", Issues: []link.ReviewIssue{{ID: 1, File: "add.go", Open: true, Reason: "boundary", First: 1, Last: 2}}}}
	p := &pool{}
	p.ResumeKey = make([]byte, 32)
	m.openContinuity(p)
	defer m.closeContinuity(false)
	first := m.checkpointReview()
	if first == "" || m.checkpointReview() != first {
		t.Fatal("checkpoint reuse")
	}
	m.inspection.view.Covered = 1
	next := m.checkpointReview()
	var stored storedReview
	if next == "" || next == first || m.sharing.resume.reviewStore.Load(&stored) != nil || stored.Evidence.Report.Covered != 1 || stored.Evidence.Report.Findings[0].Row != 0 {
		t.Fatal("evidence checkpoint not refreshed")
	}
	if err := m.writeSave(true); err != nil {
		t.Fatal(err)
	}
	n := restartModel(t, m)
	if err := n.restoreSave(true); err != nil {
		t.Fatal(err)
	}
	report := n.reviewReport()
	l := n.cycleView()
	if report == nil || !report.Historical || report.Findings[0].Row != 0 || n.currentInspection() != nil || l == nil || len(l.Issues) != 1 || l.CanRecheck || l.Active || !n.riskAck() || n.recheckLoop() == nil {
		t.Fatalf("lost or trusted archived evidence %+v %+v", report, l)
	}
	a := n.archiveReport()
	a.Diff[0] ^= 1
	n.restoreReport(a)
	if n.reviewReport() != nil || n.cycleView() != nil {
		t.Fatal("accepted different patch")
	}
}

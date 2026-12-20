package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/provider"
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

func TestInspectionRetryOnlyMissing(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "second.go") || strings.Contains(string(b), "first.go") || !strings.Contains(string(b), "review-b") {
			t.Error("wrong batch or reviewer")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"findings\":[]}"}}]}`)
	}))
	defer srv.Close()
	a := speaker{name: "A", cfg: provider.ConfiguredAgent{ID: "a", ModelID: "review-a", ProviderID: "openai", Route: provider.Route{Base: srv.URL, Protocol: provider.Chat, NoStream: true}}}
	b := a
	b.cfg.ID, b.cfg.ModelID, b.name = "b", "review-b", "B"
	run := &inspectionRun{reader: a, second: []speaker{b}}
	plan := inspectionPlan{total: 3}
	for _, file := range []string{"first.go", "second.go", "third.go"} {
		plan.inputs = append(plan.inputs, inspectInput{text: file, refs: []link.Finding{{File: file, Line: 1, Row: 1}}})
	}
	cache := make([]inspectionResult, 6)
	for i := range cache {
		cache[i].valid = i != 3
	}
	cache[0].rows = []link.Finding{{File: "first.go", Line: 1, Row: 1, Severity: "high", Reason: "review me", By: "A"}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	first := plan.review(ctx, "", "en", run, cache, func(link.Inspection) {})
	if !first.Partial || first.Completed != 2 || first.Covered != 2 || len(first.Findings) != 1 || first.Progress[0].Done != 7 || first.Progress[1].Done != 5 || first.Progress[1].Failed != 2 || len(first.Missing) != 1 || first.Missing[0] != "second.go" || calls.Load() != 0 {
		t.Fatalf("lost completed results after timeout %+v", first)
	}
	final := plan.review(t.Context(), "", "en", run, cache, func(link.Inspection) {})
	if final.Partial || final.Completed != 3 || final.Covered != 3 || !final.Risk() || len(final.Findings) != 1 || final.Progress[1].Done != 7 || calls.Load() != 1 || first.Progress[1].Done != 5 {
		t.Fatalf("invalid retry %+v", final)
	}
}

func TestReviewArchiveReadOnly(t *testing.T) {
	m := savedReviewModel(t)
	v := m.session.Live()
	m.inspection = &inspectionRun{session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff, round: v.Review.Round, finished: time.Now(), view: link.Inspection{Name: "QA", RetryID: "transient", Progress: []link.ReaderProgress{{Name: "QA", Failed: 1}}, Batches: 1, Total: 2, Covered: 2, Completed: 1, Findings: []link.Finding{{File: "add.go", Line: 5, Row: 7, Page: 1, Reason: "boundary", Severity: "high"}}}}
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
	if next == "" || next == first || m.sharing.resume.reviewStore.Load(&stored) != nil || stored.Evidence.Report.RetryID != "" || len(stored.Evidence.Report.Progress) != 0 || stored.Evidence.Report.Covered != 1 || stored.Evidence.Report.Findings[0].Row != 0 {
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

func TestInspectionProgressDoesNotInvalidateStop(t *testing.T) {
	m := savedReviewModel(t)
	v := m.session.Live()
	m.inspection = &inspectionRun{id: "generation-1", session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff, round: v.Review.Round, view: link.Inspection{Running: true, Batches: 2}}
	snapshot := m.linkView()
	initial := m.workRevision(snapshot)
	m.inspection.view.Completed = 1
	m.inspection.view.Progress = []link.ReaderProgress{{Name: "Mira", Done: 1}}
	if m.workRevision(snapshot) != initial {
		t.Fatal("progress invalidated a pending stop")
	}
	m.inspection.id = "generation-2"
	if m.workRevision(snapshot) == initial {
		t.Fatal("old stop applies to new run")
	}
	m.inspection.id = "generation-1"
	m.inspection.view.Running = false
	if m.workRevision(snapshot) == initial {
		t.Fatal("old stop still applies after completion")
	}
}

package app

import (
	"crypto/sha256"
	"encoding/json"
	"slices"

	"woody/internal/link"
)

// Only display metadata travels with the existing checked review snapshot.
// Never persist speaker bindings, live permissions, prompts, test logs or a
// resumable writer. An archive cannot be reused as a live reviewer answer.
type reviewArchive struct {
	Task             string
	Round            int
	Diff             [32]byte
	Report           *link.Inspection
	Issues           []link.ReviewIssue
	Writer, Reviewer string
	Repairs          int
}

func (a *reviewArchive) key() [32]byte {
	if a == nil {
		return [32]byte{}
	}
	b, _ := json.Marshal(a)
	return sha256.Sum256(b)
}

func (m *Model) archiveReport() *reviewArchive {
	v := m.session.Live()
	if v.Review == nil || v.Task == nil || v.Review.Stale {
		return nil
	}
	a := &reviewArchive{Task: v.Task.ID, Round: v.Review.Round}
	r := m.reviewReport()
	if r != nil && r.Running && m.lastReport != nil && m.lastReport.task == v.Task.ID && m.lastReport.diff == v.Review.Diff && m.lastReport.round == v.Review.Round {
		old := m.lastReport.view
		r = &old
	}
	if r != nil && !r.Running {
		r.Historical = true
		r.RetryID = ""
		r.Progress = nil
		r.Findings = slices.Clone(r.Findings)
		for i := range r.Findings {
			f := &r.Findings[i]
			f.Row, f.Page, f.PageRow = 0, 0, 0
		}
		a.Report = r
	}
	if p := m.cycleView(); p != nil {
		a.Issues = slices.Clone(p.Issues)
		a.Repairs, a.Writer, a.Reviewer = p.Round, p.Writer, p.Reviewer
	}
	if a.Report == nil && len(a.Issues) == 0 {
		return nil
	}
	a.Diff = sha256.Sum256([]byte(v.Review.Diff))
	return a
}
func (m *Model) restoreReport(a *reviewArchive) {
	m.inspection, m.lastReport, m.cycle = nil, nil, nil
	if a == nil {
		return
	}
	v := m.session.Live()
	if v.Task == nil || v.Review == nil || a.Task != v.Task.ID || a.Round != v.Review.Round || a.Diff != sha256.Sum256([]byte(v.Review.Diff)) || len(a.Issues) > maxReportFindings*(link.MaxRepairs+1) {
		return
	}
	if a.Report != nil {
		r := *a.Report
		if len(r.Findings) > maxReportFindings || len(r.Missing) > 256 {
			return
		}
		r.Historical, r.Running = true, false
		r.RetryID = ""
		r.Progress = nil
		r.Name = limited(scrub(r.Name), 200)
		r.Missing = nil
		if r.Error != "" {
			r.Partial = true
			r.Error = ""
		}
		for i := range r.Findings {
			f := &r.Findings[i]
			f.File, f.Reason, f.Fix, f.By = scrub(f.File), scrub(f.Reason), scrub(f.Fix), scrub(f.By)
			f.Row, f.Page, f.PageRow = 0, 0, 0
		}
		m.inspection = &inspectionRun{session: m.session, task: a.Task, diff: v.Review.Diff, phase: v.Phase, round: a.Round, view: r}
	}
	if len(a.Issues) > 0 {
		for i := range a.Issues {
			it := &a.Issues[i]
			it.File, it.Reason = scrub(it.File), scrub(it.Reason)
		}
		m.cycle = &repairCycle{session: m.session, task: a.Task, phase: v.Phase, reviewRound: a.Round, diff: v.Review.Diff,
			view: link.RepairLoop{Issues: a.Issues, Round: a.Repairs, Pending: true, Reason: "待复核", Reviewer: scrub(a.Reviewer), Writer: scrub(a.Writer)}}
	}
}
func (m *Model) reviewStatus() string {
	if p := m.cycleView(); p != nil {
		if p.Active {
			return "running"
		}
		return p.AlertState()
	}
	if r := m.reviewReport(); r != nil {
		if r.Historical || r.Error != "" || r.Partial || r.Running {
			return "review-pending"
		}
		if len(r.Findings) > 0 {
			return "review-findings"
		}
	}
	if rev := m.session.Live().Review; rev != nil && rev.TestStatus == "failed" {
		return "review-pending"
	}
	return "reviewing"
}
func (m *Model) riskAck() bool {
	if m.reviewReport().Risk() {
		return true
	}
	if l := m.cycleView(); l != nil {
		if l.Pending {
			return true
		}
		for _, item := range l.Issues {
			if item.Open && item.Severity == "high" {
				return true
			}
		}
	}
	return false
}

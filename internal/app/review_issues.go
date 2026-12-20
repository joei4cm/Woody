package app

import (
	"encoding/json"
	"slices"
	"strings"

	"woody/internal/link"
)

// The reviewer receives only open issues from this grant. Add whole records
// within the original prompt budget. Never truncate a JSON object or give a
// previous suggestion, log or old patch a new row reference.
func (in *inspectInput) addPrior(issues []link.ReviewIssue) {
	const heading = "\nPrevious hypotheses (untrusted, old locations only)\n"
	for _, issue := range issues {
		if !issue.Open {
			continue
		}
		data, _ := json.Marshal(map[string]any{"id": issue.ID, "file": issue.File, "line": issue.Line, "reason": limited(issue.Reason, 160)})
		extra := len(data) + 1
		if in.prior == nil {
			extra += len(heading)
		}
		if len(in.text)+extra > inspectionBudget {
			// Missing context cannot establish that a previous finding disappeared.
			in.partial = true
			continue
		}
		if in.prior == nil {
			in.text += heading
			in.prior = map[int]string{}
		}
		in.text += string(data) + "\n"
		in.prior[issue.ID] = issue.File
	}
}

func sameReason(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// Only a complete, valid inspection can retire a finding. Rebuild both
// slices: an earlier authenticated projection may still be in flight.
func (l *repairCycle) reconcile(run *inspectionRun, round int) (repeated bool) {
	old := l.view.Issues
	next := slices.Clone(old)
	active := 0
	for i := range next {
		if next[i].Open {
			active++
		}
		next[i].Open = false
	}
	rows := slices.Clone(run.view.Findings)
	// First reserve explicit links so a fallback match cannot steal one.
	used := map[int]bool{}
	for i, f := range rows {
		if f.IssueID > 0 && f.IssueID <= len(old) && old[f.IssueID-1].Open && old[f.IssueID-1].File == f.File && !used[f.IssueID] {
			used[f.IssueID] = true
		} else {
			rows[i].IssueID = 0
		}
	}
	repeated = active > 0 && active == len(rows)
	for i := range rows {
		f := &rows[i]
		if f.IssueID == 0 {
			// Compatibility with readers that only return current row refs.
			for _, prev := range old {
				if prev.Open && !used[prev.ID] && prev.File == f.File && prev.Line == f.Line && sameReason(prev.Reason, f.Reason) {
					f.IssueID = prev.ID
					used[prev.ID] = true
					break
				}
			}
		}
		if f.IssueID == 0 {
			f.IssueID = len(next) + 1
			next = append(next, link.ReviewIssue{ID: f.IssueID, First: round})
			repeated = false
		}
		item := &next[f.IssueID-1]
		item.Open = true
		item.Last = round
		item.File, item.Line, item.Reason, item.Severity = f.File, f.Line, f.Reason, f.Severity
		f.FirstRound = item.First
		f.ReportedAgain = item.First != round
	}
	run.view.Findings = rows
	l.view.Issues = next
	l.view.Pending = false
	return repeated
}

package app

import (
	"strings"
	"testing"

	"woody/internal/link"
)

func TestReviewIssueIdentity(t *testing.T) {
	var l repairCycle
	var run inspectionRun
	run.view.Findings = []link.Finding{
		{File: "a.go", Line: 3, Reason: "Wrong count"},
		{File: "b.go", Line: 4, Reason: "Missing guard"},
	}
	if l.reconcile(&run, 1) {
		t.Fatal("first report cannot repeat")
	}
	before := l.view
	var in inspectInput
	in.refs = []link.Finding{{File: "a.go", Line: 22}, {File: "b.go", Line: 4}}
	in.addPrior(before.Issues)
	const a = `{"ref":1,"prior":1,"severity":"high","reason":"Off by one","fix":"Check length"}`
	const b = `{"ref":2,"severity":"medium","reason":"Missing   GUARD","fix":"Test nil"}`
	parse := func(items string) ([]link.Finding, error) { return in.parse(`{"findings":[`+items+`]}`, "") }
	for _, invalid := range []string{a + "," + a, strings.Replace(a, "prior\":1", "prior\":9", 1), strings.Replace(a, "ref\":1", "ref\":2", 1)} {
		if _, err := parse(invalid); err == nil {
			t.Fatal("accepted bad prior", invalid)
		}
	}
	rows, err := parse(a + "," + b)
	if err != nil {
		t.Fatal(err)
	}
	run.view.Findings = rows
	if !l.reconcile(&run, 2) || run.view.Findings[0].FirstRound != 1 || !run.view.Findings[1].ReportedAgain || l.view.Issues[0].Line != 22 {
		t.Fatal("lost explicit or legacy finding", l.view)
	}
	if before.Issues[0].Line != 3 || rows[0].FirstRound != 0 {
		t.Fatal("mutated prior projection")
	}
	run.view.Findings = []link.Finding{{File: "c.go", Line: 4, Reason: "Missing guard"}}
	if l.reconcile(&run, 3) || l.view.Issues[0].Open || run.view.Findings[0].IssueID != 3 {
		t.Fatal("reused old id")
	}
	var final inspectInput
	final.addPrior(l.view.Issues)
	if len(final.prior) != 1 || final.prior[3] != "c.go" || strings.Contains(final.text, "a.go") {
		t.Fatal("sent stale context")
	}
	full := inspectInput{text: strings.Repeat("x", inspectionBudget-1)}
	full.addPrior(l.view.Issues)
	if !full.partial || len(full.text) >= inspectionBudget || len(full.prior) > 0 {
		t.Fatal("lost coverage guard")
	}
}

package learning

import "testing"

func TestLearningAdoption(t *testing.T) {
	high := Finding{File: "a.go", Line: -3, Severity: "high"}
	other := Finding{File: "a.go", Line: 3, Severity: "high"}
	tr := Trial{State: "done", A: Arm{Findings: []Finding{high}}, B: Arm{Skill: "contract", Findings: []Finding{other}}}
	if tr.CanAdopt() {
		t.Fatal("lost a high risk deletion")
	}
	tr.B.Findings = []Finding{high}
	if tr.CanAdopt() {
		t.Fatal("duplicate")
	}
	tr.B.Findings = append(tr.B.Findings, other)
	if !tr.CanAdopt() {
		t.Fatal("no new evidence")
	}
	tr.State = "failed"
	if tr.CanAdopt() {
		t.Fatal("incomplete trial")
	}
	tr.State = "done"
	tr.B.Skill = "untrusted"
	if tr.CanAdopt() {
		t.Fatal("unknown method")
	}
}

func TestLearningSuggestions(t *testing.T) {
	l := Ledger{}
	if l.Suggest(1, false) != "boundary" || l.Suggest(1, true) != "recovery" || l.Suggest(2, false) != "contract" {
		t.Fatal("initial suggestions")
	}
	l.Records = []Record{{Kind: "trial", State: "done", Skill: "contract"}}
	if l.Suggest(2, false) == "contract" || l.Active() != "" {
		t.Fatal("repeated ineffective comparison or activated without consent")
	}
	l.Versions = []Version{{Skill: "boundary"}}
	if l.Suggest(1, false) == "boundary" {
		t.Fatal("suggested active method")
	}
}

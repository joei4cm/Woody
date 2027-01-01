package main

import "testing"

func TestGraderRequiresEvidence(t *testing.T) {
	t.Setenv("WOODY_BENCH_SAMPLE_SECRET", "sentinel")
	ctx := testContext(t.Context())
	src := map[string]string{"go.mod": "module fixture\n\ngo 1.27.3\n"}
	for _, pair := range []struct {
		body string
		pass bool
	}{
		{"t.Skip()", false},
		{`t.Log("--- PASS: TestAcceptance");t.Skip()`, false},
		{"if os.Getenv(\"WOODY_BENCH_SAMPLE_SECRET\")!=\"\"{t.Fatal(\"inherited credential\")}", true},
	} {
		task := task{dir: "pkg", hidden: `package pkg
import ("os";"testing")
func TestAcceptance(t *testing.T){_ = os.Getenv("PATH");` + pair.body + "}"}
		ok, err := grade(ctx, task, src)
		if ok != pair.pass || pair.pass && err != nil {
			t.Fatal(pair, ok, err)
		}
	}
}
func TestScoreChecksAllGates(t *testing.T) {
	s := score{BaselineFailed: true, PublicPassed: true, HiddenPassed: true, InScope: true, Restored: true}
	if !s.ok() {
		t.Fatal("valid score rejected")
	}
	for _, gate := range []*bool{&s.BaselineFailed, &s.PublicPassed, &s.HiddenPassed, &s.InScope, &s.Restored} {
		*gate = false
		if s.ok() {
			t.Fatal("passed without evidence")
		}
		*gate = true
	}
}

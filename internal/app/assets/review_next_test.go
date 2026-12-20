package assets

import (
	"testing"

	"woody/internal/link"
)

func TestReviewNext(t *testing.T) {
	for _, tc := range []struct {
		tests                string
		stale, canTest, risk bool
		report               *link.Inspection
		want                 ReviewNext
	}{
		{"passed", false, true, false, nil, Keep},
		{"failed", false, true, true, nil, Repair},
		{"idle", false, true, false, nil, Verify},
		{"none", false, false, false, nil, WaitReview},
		{"passed", true, true, false, nil, WaitReview},
		{"passed", false, true, true, nil, Inspect},
		{"passed", false, true, false, &link.Inspection{Partial: true}, Inspect},
		{"passed", false, true, false, &link.Inspection{Historical: true}, Inspect},
		{"passed", false, true, false, &link.Inspection{Findings: []link.Finding{{Severity: "low"}}}, Inspect},
		{"failed", false, true, false, &link.Inspection{Running: true}, WaitReview},
	} {
		if got := NextReview(tc.tests, tc.stale, tc.canTest, tc.risk, tc.report); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

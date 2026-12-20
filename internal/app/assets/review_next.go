package assets

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

// ReviewNext is a presentation hint, never an authorization to run a tool.
// No evidence, a stale report or pending feedback must not look like a pass.
type ReviewNext int

const (
	WaitReview ReviewNext = iota
	Repair
	Verify
	Inspect
	Keep
)

func NextReview(tests string, stale, canTest, risk bool, report *link.Inspection) ReviewNext {
	switch {
	case stale || tests == "running" || report != nil && report.Running:
		return WaitReview
	case tests == "failed":
		return Repair
	case tests != "passed" && canTest:
		return Verify
	case risk || report.Risk() || report != nil && len(report.Findings) > 0:
		return Inspect
	case tests == "passed":
		return Keep
	default:
		return WaitReview
	}
}

// Preserve the user's wording and never attach logs implicitly.
func DraftRepair(c *ui.Context, text *string) {
	if strings.TrimSpace(*text) == "" {
		*text = locale.T(c, "修复失败的测试，保留原有行为，并用同一命令复测。")
	}
}

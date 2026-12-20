package app

import (
	"strings"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/redact"
)

func (m *Model) timeline() []link.TimelineItem {
	state := m.sessionState()
	if state == core.StateRepoOpen || state == core.StateTaskDraft || state == core.StateIdle {
		return nil
	}
	items := m.session.Activity()
	red := redact.Environment()
	out := make([]link.TimelineItem, 0, len(items)+1)
	for _, a := range items {
		name := stepLabel(a.Name)
		if a.Name == "go-test" {
			name = "运行验证"
		}
		status := a.Status
		if status == "started" && state != core.StateRunning && state != core.StatePlanning && a.Name != "重新验证" {
			status = "cancelled"
		}
		duration := int64(0)
		if !a.Finished.IsZero() {
			duration = max(0, a.Finished.Sub(a.Started).Milliseconds())
		}
		clean := func(s string) string { return limited(red.String(hideRoot(s, m.repoPath)), 200) }
		out = append(out, link.TimelineItem{Name: clean(name), Detail: clean(a.Detail), Status: status, At: a.Started.UnixMilli(), Duration: duration})
	}
	if review := m.currentInspection(); review != nil {
		a := link.TimelineItem{Name: "独立复核", Detail: review.Name, At: m.inspection.started.UnixMilli(), Status: "started"}
		if !review.Running {
			a.Duration = m.inspection.finished.Sub(m.inspection.started).Milliseconds()
			a.Status = "done"
			if review.Error != "" {
				a.Status = "failed"
			}
		}
		out = append(out, a)
	}
	return out
}

func hideRoot(s, repo string) string {
	if repo != "" {
		s = strings.ReplaceAll(s, repo, "<project>")
	}
	return s
}

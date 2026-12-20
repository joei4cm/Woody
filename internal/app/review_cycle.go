package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
)

// The host owns this one-shot grant. It is never serialized or restored.
// Only the original task's executor can write. Each review uses the same
// reader binding and a fresh set of host-issued line references.
type repairCycle struct {
	session                                      *core.Session
	task, phase, language, previous, fingerprint string
	reader                                       speaker
	view                                         link.RepairLoop
	seen                                         map[[32]byte]bool
	cancel                                       context.CancelFunc
}

func (l *repairCycle) sameReader(r speaker) bool { return reflect.DeepEqual(l.reader, r) }

func (m *Model) cycleActive() bool {
	return m.cycle != nil && m.cycle.view.Active
}

func (m *Model) cycleView() *link.RepairLoop {
	l := m.cycle
	if l == nil || l.session != m.session {
		return nil
	}
	v := m.session.Live()
	if v.Task == nil || v.Task.ID != l.task {
		return nil
	}
	p := l.view
	if !p.Active && (v.State != core.StateReviewing || v.Phase != l.phase || v.Review == nil || v.Review.Stale) {
		return nil
	}
	if p.Active && p.Stage == "edit" && v.Status["go-test"] == "started" {
		p.Stage = "test"
	}
	return &p
}

func (m *Model) canCycle(v core.LiveView) bool {
	return !m.cycleActive() && v.State == core.StateReviewing && v.Task != nil && v.Review != nil &&
		!v.Review.Stale && v.Review.TestStatus != core.TestRunning && len(v.Review.Files) > 0 &&
		!v.Verification.Skip && v.Review.TestCommand == v.Verification.Label() && !v.Conflict &&
		!m.resident.shuttingDown && !m.feedbackOpen && !m.decisionOpen && !m.confirmKeep && !m.confirmRevert
}

func (m *Model) startCycle(id, language string) error {
	v := m.session.Live()
	if !m.canCycle(v) || !m.independent(id, v.Task) {
		return changed
	}
	reader, ok := m.readSpeaker(id)
	if !ok {
		return changed
	}
	report := m.currentInspection()
	if report != nil && report.Running {
		return changed
	}
	if err := m.session.CheckReview(); err != nil {
		return err
	}
	l := &repairCycle{session: m.session, task: v.Task.ID, phase: v.Phase, language: locale.Tag(language), reader: reader,
		seen: map[[32]byte]bool{sha256.Sum256([]byte(v.Review.Diff)): true},
		view: link.RepairLoop{Active: true, Stage: "review", Writer: limited(scrub(v.Task.AgentRef.Name), 96), Reviewer: limited(scrub(reader.name), 96)}}
	m.cycle = l
	m.panel = "review"
	m.reader = id
	if report != nil && report.Error == "" && len(report.Findings) > 0 && l.sameReader(m.inspection.reader) {
		m.afterInspection(l, m.inspection)
		return nil
	}
	if err := m.inspect(id, l.language, l); err != nil {
		m.cycle = nil
		return err
	}
	return nil
}

// Encode only validated locations and model suggestions. No output tail,
// action flags, credentials or repository paths from a remote request.
func repairEvidence(findings []link.Finding) string {
	type item struct {
		File                  string
		Line                  int
		Severity, Reason, Fix string
	}
	var out []item
	for _, f := range findings {
		out = append(out, item{f.File, f.Line, f.Severity, f.Reason, f.Fix})
	}
	data, _ := json.Marshal(out)
	return string(data)
}

// Reordering the same issues or rephrasing the proposed fix is not progress.
func findingKey(findings []link.Finding) string {
	var keys []string
	for _, f := range findings {
		b, _ := json.Marshal([]any{f.File, f.Line, strings.ToLower(strings.Join(strings.Fields(f.Reason), " "))})
		keys = append(keys, string(b))
	}
	slices.Sort(keys)
	return strings.Join(keys, "\n")
}

func (m *Model) afterInspection(l *repairCycle, run *inspectionRun) {
	if l != m.cycle || !l.view.Active {
		return
	}
	r := run.view
	n := len(r.Findings)
	if r.Error == "" && !r.Partial {
		l.view.Remaining = n
	}
	if l.view.Round == 0 {
		l.view.Found = n
	}
	v := l.session.Live()
	reader, ok := m.readSpeaker(l.reader.id)
	switch {
	case !ok || !l.sameReader(reader) || !m.independent(l.reader.id, v.Task) || m.resident.shuttingDown || run.phase != v.Phase || v.Review == nil || v.Review.Diff != run.diff:
		m.finishCycle(l, "审查已变化，请重新核对")
	case r.Error != "":
		m.finishCycle(l, r.Error)
	case r.Partial:
		m.finishCycle(l, "仅覆盖部分差异")
	case n == 0:
		if v.Review.TestStatus != core.TestPassed {
			m.finishCycle(l, "验证未通过，已暂停返修")
		} else {
			m.finishCycle(l, "等待人工验收")
		}
	case l.view.Round >= link.MaxRepairs:
		m.finishCycle(l, "已达返修上限")
	default:
		evidence := repairEvidence(r.Findings)
		key := findingKey(r.Findings)
		if l.fingerprint == key {
			m.finishCycle(l, "问题重复或没有新改动")
			return
		}
		l.fingerprint = key
		l.previous = limited(key, 500)
		l.session.RecordInspection(run.phase, r.Name, run.started, run.finished)
		l.view.Round++
		l.view.Stage = "edit"
		m.inspection = nil
		ctx, cancel := context.WithCancel(context.Background())
		l.cancel = cancel
		go func() {
			defer cancel()
			err := l.session.RepairAt(ctx, run.phase, evidence, m.poke)
			m.mu.Lock()
			defer m.poke()
			defer m.mu.Unlock()
			if l != m.cycle || !l.view.Active {
				return
			}
			l.cancel = nil
			m.afterRepair(l, v.Review.Round, err)
		}()
	}
}

func (m *Model) afterRepair(l *repairCycle, round int, err error) {
	v := l.session.Live()
	if v.Task == nil || v.Task.ID != l.task || l.session != m.session {
		m.finishCycle(l, "审查已变化，请重新核对")
		return
	}
	m.recordTask(v.State)
	m.diffFile = ""
	m.navigator = reviewMap{}
	m.includeLog = false
	m.quote = ""
	m.scheduleContinuity()
	l.phase = v.Phase
	switch {
	case l.view.Stopping || v.State == core.StateCancelled:
		m.finishCycle(l, "已取消")
	case err != nil || v.Review == nil || v.Review.Stale || v.Conflict || m.resident.shuttingDown:
		m.finishCycle(l, "审查已变化，请重新核对")
	case v.Review.Round != round+1:
		m.finishCycle(l, "返修失败，请检查执行记录")
	case v.Review.TestStatus != core.TestPassed || v.Review.TestCommand != v.Verification.Label():
		m.finishCycle(l, "验证未通过，已暂停返修")
	default:
		key := sha256.Sum256([]byte(v.Review.Diff))
		if l.seen[key] || len(v.Review.Files) == 0 {
			m.finishCycle(l, "问题重复或没有新改动")
			return
		}
		l.seen[key] = true
		l.view.Stage = "review"
		if err := m.inspect(l.reader.id, l.language, l); err != nil {
			m.finishCycle(l, "审查已变化，请重新核对")
		}
	}
}

func (m *Model) stopCycle() {
	l := m.cycle
	if !m.cycleActive() || l.view.Stopping {
		return
	}
	l.view.Stopping = true
	if l.cancel != nil {
		l.cancel()
		_ = l.session.Cancel()
		return // Wait for rollback before releasing the review.
	}
	m.stopInspection()
	m.finishCycle(l, "已取消")
}

func (m *Model) finishCycle(l *repairCycle, reason string) {
	if l == nil || m.cycle != l || !l.view.Active {
		return
	}
	l.view.Active = false
	l.view.Stopping = false
	l.view.Reason = reason
	if m.session != l.session {
		return
	}
	v := m.session.Live()
	if v.Task == nil || v.Task.ID != l.task {
		return
	}
	l.phase = v.Phase
	m.recordTask(v.State)
	if reason == "等待人工验收" {
		m.alert("reviewing", 0)
	} else if reason != "已取消" {
		m.alert("failed", 0)
	}
	m.scheduleContinuity()
}

package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"reflect"
	"strings"

	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
)

// The host owns this one-shot grant. It is never serialized or restored.
// Only the original task's executor can write. Each review uses the same
// reader binding and a fresh set of host-issued line references.
type repairCycle struct {
	session               *core.Session
	task, phase, language string
	reader                speaker
	second                []speaker
	diff                  string
	reviewRound           int
	view                  link.RepairLoop
	seen                  map[[32]byte]bool
	cancel                context.CancelFunc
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
	if !p.Active && (v.State != core.StateReviewing || v.Review == nil || v.Review.Diff != l.diff || v.Review.Round != l.reviewRound || v.Review.Stale) {
		return nil
	}
	if p.Active && p.Stage == "edit" && v.Status["go-test"] == "started" {
		p.Stage = "test"
	}
	if !p.Active && v.Phase != l.phase {
		p.Pending = true
		p.Reason = "待复核"
	}
	p.CanRecheck = !p.Active && p.Pending && l.view.Reason != "仅覆盖部分差异" && m.canCycle(v)
	if p.CanRecheck && l.reader.id == "" {
		p.CanRecheck = false
	}
	if p.CanRecheck {
		p.CanRecheck = m.readersMatch(l.reader, l.second, v.Task)
	}
	return &p
}

func (m *Model) canCycle(v core.LiveView) bool {
	return !m.borrowedBatch() && !m.cycleActive() && v.State == core.StateReviewing && v.Task != nil && v.Task.TrialAgent == nil && v.Review != nil &&
		!v.Review.Stale && v.Review.TestStatus != core.TestRunning && len(v.Review.Files) > 0 &&
		!v.Verification.Skip && v.Review.TestCommand == v.Verification.Label() && !v.Conflict &&
		!m.resident.shuttingDown && !m.feedbackOpen && !m.decisionOpen && !m.confirmKeep && !m.confirmRevert
}

func (m *Model) startCycle(id, language string, extra ...string) error {
	v := m.session.Live()
	if m.trialRunning() || !m.canCycle(v) || !m.independent(id, v.Task) {
		return changed
	}
	reader, ok := m.readSpeaker(id)
	if !ok {
		return changed
	}
	second, valid := m.secondReader(id, extra, v.Task)
	if !valid {
		return changed
	}
	report := m.currentInspection()
	if report != nil && report.Running {
		return changed
	}
	if err := m.session.CheckReview(); err != nil {
		return err
	}
	l := &repairCycle{session: m.session, task: v.Task.ID, phase: v.Phase, language: locale.Tag(language), reader: reader, second: second,
		seen: map[[32]byte]bool{sha256.Sum256([]byte(v.Review.Diff)): true},
		view: link.RepairLoop{Pending: true, Active: true, Stage: "review", Writer: limited(scrub(v.Task.Author().Name), 96), Reviewer: readerNames(reader, second)}}
	previous := m.cycle
	m.cycle = l
	m.panel = "review"
	m.reader = id
	if report != nil && m.inspection.skill == m.activeMethod() && !report.Historical && reflect.DeepEqual(second, m.inspection.second) && report.Error == "" && len(report.Findings) > 0 && l.sameReader(m.inspection.reader) {
		m.afterInspection(l, m.inspection)
		return nil
	}
	if err := m.inspect(id, l.language, l); err != nil {
		m.cycle = previous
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

func (m *Model) afterInspection(l *repairCycle, run *inspectionRun) {
	if l != m.cycle || !l.view.Active {
		return
	}
	r := run.view
	v := l.session.Live()
	reader, ok := m.readSpeaker(l.reader.id)
	switch {
	case !ok || !l.sameReader(reader) || !m.independent(l.reader.id, v.Task) || m.resident.shuttingDown || run.phase != v.Phase || v.Review == nil || v.Review.Diff != run.diff:
		m.finishCycle(l, "审查已变化，请重新核对")
	case r.Error != "":
		m.finishCycle(l, r.Error)
	case r.Partial:
		m.finishCycle(l, "仅覆盖部分差异")
	default:
		m.handleReport(l, run, v)
	}
}

func (m *Model) handleReport(l *repairCycle, run *inspectionRun, v core.LiveView) {
	r := run.view
	n := len(r.Findings)
	repeated := l.reconcile(run, v.Review.Round)
	l.view.Remaining = n
	if l.view.Round == 0 {
		l.view.Found = n
	}
	switch {
	case n == 0:
		if v.Review.TestStatus != core.TestPassed {
			l.view.Pending = true
			m.finishCycle(l, "验证未通过，已暂停返修")
		} else {
			m.finishCycle(l, "等待人工验收")
		}
	case l.view.CheckOnly:
		// A fresh verification grant never authorizes another edit.
		m.finishCycle(l, "仍有问题待处理")
	case l.view.Round >= link.MaxRepairs:
		m.finishCycle(l, "已达返修上限")
	case repeated:
		m.finishCycle(l, "问题重复或没有新改动")
	default:
		evidence := repairEvidence(r.Findings)
		if m.batch != nil {
			owners, err := m.batch.RepairOwners(l.task, evidence)
			if err != nil {
				m.finishCycle(l, "请核对返修负责人和文件范围")
				return
			}
			l.view.Writer = limited(scrub(strings.Join(owners, " · ")), 160)
		}
		l.view.Pending = true
		l.session.RecordInspection(run.phase, r.Name, run.started, run.finished, false)
		l.view.Round++
		l.view.Stage = "edit"
		m.inspection = nil
		parent := context.Background()
		if m.meter != nil && m.meter.id == l.task {
			parent = m.meter.context()
		}
		ctx, cancel := context.WithCancel(parent)
		finishExecution := m.beginExecution()
		l.cancel = cancel
		go func() {
			defer cancel()
			started := false
			err := l.session.RepairAt(ctx, run.phase, evidence, func() { started = true; m.poke() })
			m.mu.Lock()
			defer m.poke()
			defer m.mu.Unlock()
			if l != m.cycle || !l.view.Active {
				return
			}
			if started {
				finishExecution()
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
		if !l.view.CheckOnly {
			_ = l.session.Cancel()
		}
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
	if v.Review != nil {
		l.diff = v.Review.Diff
		l.reviewRound = v.Review.Round
	}
	m.recordTask(v.State)
	if reason == "等待人工验收" {
		m.alert("reviewing", 0)
	} else if reason != "已取消" {
		m.alert(l.view.AlertState(), 0)
	}
	m.scheduleContinuity()
}

// Recheck is a new, validation-only grant, not a renewal of the write
// budget. A fresh identity also fences callbacks from a cancelled reader.
func (m *Model) recheckLoop() error {
	p := m.cycleView()
	if m.trialRunning() || p == nil || !p.CanRecheck {
		return changed
	}
	next := *m.cycle
	next.phase = next.session.Live().Phase
	next.view.Pending = true
	if err := next.session.CheckReview(); err != nil {
		return err
	}
	l := &next
	l.view.Active, l.view.CheckOnly = true, true
	l.view.Stage, l.view.Reason = "test", ""
	ctx, cancel := context.WithCancel(context.Background())

	l.cancel = cancel
	if run := m.inspection; run != nil && run.session == l.session && run.phase == l.phase && !run.view.Running {
		l.session.RecordInspection(run.phase, run.view.Name, run.started, run.finished, run.view.Error != "")
	}
	m.stopInspection()
	m.cycle = l
	m.reader, m.panel = l.reader.id, "review"
	approvedPhase := l.phase
	go func() {
		defer cancel()
		err := l.session.RerunTestsAt(ctx, approvedPhase, m.poke)
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if m.cycle != l || !l.view.Active {
			return
		}
		l.cancel = nil
		v := l.session.Live()
		l.phase = v.Phase
		switch {
		case l.view.Stopping || ctx.Err() != nil:
			m.finishCycle(l, "已取消")
		case err != nil || v.Review == nil || v.Review.Stale || v.Task == nil || v.Task.ID != l.task || m.session != l.session || m.resident.shuttingDown:
			m.finishCycle(l, "审查已变化，请重新核对")
		case v.Review.TestStatus != core.TestPassed:
			m.finishCycle(l, "验证未通过，已暂停返修")
		default:
			l.view.Stage = "review"
			if err := m.inspect(l.reader.id, l.language, l); err != nil {
				m.finishCycle(l, "审查已变化，请重新核对")
			}
		}
	}()
	return nil
}

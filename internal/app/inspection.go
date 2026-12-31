package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	"woody/internal/core"
	"woody/internal/link"
)

type inspectionRun struct {
	project           *projectRuntime
	skill             string
	files             int
	calls             atomic.Int32
	id                string
	retry             *inspectionRetry
	reader            speaker
	second            []speaker
	round             int
	session           *core.Session
	started, finished time.Time
	task, phase, diff string
	cancel            context.CancelFunc
	view              link.Inspection
}

// Refer to host-issued row numbers only. A model cannot choose a local
// path or turn a suggestion into an executable operation.
type inspectInput struct {
	prior   map[int]string
	text    string
	refs    []link.Finding
	partial bool
}

const inspectionBudget = 22000

func prepareInspection(r *core.Review, root string) inspectInput {
	plan := inspectionBatches(r, root, nil)
	if len(plan.inputs) == 0 {
		return inspectInput{partial: true}
	}
	in := plan.inputs[0]
	in.partial = plan.partial || len(plan.inputs) > 1
	return in
}

func (in inspectInput) parse(text, root string) ([]link.Finding, error) {
	bad := errors.New("审查结果无法定位，请重试")
	var response struct {
		Findings []struct {
			Ref, Prior            int
			Severity, Reason, Fix string
		}
	}
	if len(text) > 64000 || json.Unmarshal([]byte(text), &response) != nil || response.Findings == nil || len(response.Findings) > 8 {
		return nil, bad
	}
	var out []link.Finding
	used := map[int]bool{}
	for _, item := range response.Findings {
		if item.Ref < 1 || item.Ref > len(in.refs) || (item.Severity != "high" && item.Severity != "medium" && item.Severity != "low") {
			return nil, bad
		}
		p := in.refs[item.Ref-1]
		if item.Prior != 0 {
			if file, ok := in.prior[item.Prior]; !ok || used[item.Prior] || file != p.File {
				return nil, bad
			}
			p.IssueID = item.Prior
			used[item.Prior] = true
		}
		p.Severity = item.Severity
		p.Reason = limited(reviewPatch(strings.TrimSpace(item.Reason), "", root), 360)
		p.Fix = limited(reviewPatch(strings.TrimSpace(item.Fix), "", root), 360)
		if p.Reason == "" || p.Fix == "" || strings.ContainsRune(p.Reason+p.Fix, 0) {
			return nil, bad
		}
		out = append(out, p)
	}
	return out, nil
}

func (m *Model) independent(id string, task *core.Task) bool {
	if task == nil || id == "" || id == "fake" || id == task.AgentRef.ID || id == "provider:"+task.AgentRef.ID || id == m.selectedID || id == task.Assignee.ID || id == task.Writer().ID || id == task.Author().ID {
		return false
	}
	for _, p := range m.parts {
		if id == p.Member {
			return false
		}
	}
	if m.batch != nil {
		for _, j := range m.batch.Jobs {
			if id == j.Member {
				return false
			}
			for _, b := range j.Backups {
				if b.Member == id {
					return false
				}
			}
		}
	}
	cfg, _ := m.binding(id)
	return cfg.Transport == "" && cfg.CLIArgs == ""
}

func (m *Model) currentInspection() *link.Inspection {
	r := m.reviewReport()
	if r != nil && r.Historical {
		return nil
	}
	return r
}

func (m *Model) reviewReport() *link.Inspection {
	run := m.inspection
	if run == nil {
		return nil
	}
	v := m.session.Live()
	if run.session != m.session || v.Task == nil || v.Review == nil || v.Task.ID != run.task || run.round != v.Review.Round || run.view.Running && v.Phase != run.phase || v.Review.Diff != run.diff || v.Review.Stale {
		m.stopInspection()
		return nil
	}
	// Never mutate an already projected snapshot.
	result := run.view
	result.Historical = result.Historical || v.Phase != run.phase || run.skill != m.activeMethod()
	if result.Historical || result.RetryID != "" && !m.readersMatch(run.reader, run.second, v.Task) {
		result.RetryID = ""
	}
	return &result
}

// Bind confirmations to a specific run, without making a progress tick
// invalidate a remote device's pending Stop action.
func (m *Model) inspectionRevision() any {
	r := m.reviewReport()
	if r != nil && r.Running {
		return m.inspection.id
	}
	return r
}
func (m *Model) stopInspection() {
	if m.inspection != nil && m.inspection.cancel != nil {
		m.inspection.cancel()
		m.recordInspection(m.inspection, "cancelled")
		m.inspection, m.lastReport = m.lastReport, nil
		return
	}
	m.inspection = nil
}

// Additional reviewers must be explicitly selected for each grant.
func (m *Model) secondReader(id string, extra []string, task *core.Task) ([]speaker, bool) {
	if len(extra) == 0 {
		return nil, true
	}
	if len(extra) != 1 || extra[0] == id || !m.independent(extra[0], task) {
		return nil, false
	}
	s, ok := m.readSpeaker(extra[0])
	if !ok {
		return nil, false
	}
	return []speaker{s}, true
}
func (m *Model) readersMatch(first speaker, second []speaker, t *core.Task) bool {
	for _, s := range append([]speaker{first}, second...) {
		curr, ok := m.readSpeaker(s.id)
		if !ok || !reflect.DeepEqual(curr, s) || !m.independent(s.id, t) {
			return false
		}
	}
	return true
}
func readerNames(first speaker, second []speaker) string {
	names := []string{limited(scrub(first.name), 96)}
	for _, s := range second {
		names = append(names, limited(scrub(s.name), 96))
	}
	return strings.Join(names, " · ")
}
func (m *Model) inspectReview(id, language string, extra ...string) error {
	if m.cycleActive() {
		return changed
	}
	// Repeating a read with the exact same participants may reuse the
	// hypotheses, never the prior write grant or an archived reader.
	if p := m.cycleView(); p != nil && m.cycle.reader.id == id && len(extra) == len(m.cycle.second) && (len(extra) == 0 || extra[0] == m.cycle.second[0].id) && m.readersMatch(m.cycle.reader, m.cycle.second, m.session.Task()) && len(p.Issues) <= 2*maxReportFindings {
		next := *m.cycle
		next.view.CheckOnly, next.view.Active, next.view.Pending = true, true, true
		next.view.Stage, next.view.Reason = "inspect", ""
		next.phase = next.session.Live().Phase
		if err := m.inspect(id, language, &next); err != nil {
			return err
		}
		m.cycle = &next
		return nil
	}
	if err := m.inspect(id, language, nil, extra...); err != nil {
		return err
	}
	m.cycle = nil
	return nil
}

func (m *Model) inspect(id, language string, cycle *repairCycle, extra ...string) error {
	v := m.session.Live()
	if current := m.currentInspection(); m.trialRunning() || current != nil && current.Running {
		return changed
	}
	if v.Review == nil || v.Review.Stale || v.Review.TestStatus == core.TestRunning || !m.independent(id, v.Task) {
		return changed
	}
	s, ok := m.readSpeaker(id)
	if !ok {
		return changed
	}
	if err := m.session.CheckReview(); err != nil {
		return err
	}
	root := m.repoPath
	var prior []link.ReviewIssue
	var second []speaker
	if cycle != nil {
		if !cycle.sameReader(s) || !m.readersMatch(s, cycle.second, v.Task) {
			return changed
		}
		prior = cycle.view.Issues
		second = cycle.second
	} else {
		second, ok = m.secondReader(id, extra, v.Task)
		if !ok {
			return changed
		}
	}
	plan := inspectionBatches(v.Review, root, prior)
	if len(plan.inputs) == 0 {
		return errors.New("没有可复核的文本差异")
	}
	run := &inspectionRun{skill: m.activeMethod(), reader: s, second: second, round: v.Review.Round, session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff}
	m.launchInspection(run, cycle, inspectionRetry{plan: plan, language: language, results: make([]inspectionResult, len(plan.inputs)*(1+len(second)))})
	return nil
}

// A retry is a fresh read-only grant. It never inherits the right to edit,
// run tests or choose different providers. All inputs stay on this host.
func (m *Model) retryInspection(id string) error {
	report := m.currentInspection()
	if m.trialRunning() || report == nil || id == "" || report.RetryID != id || m.inspection.retry == nil || m.cycleActive() ||
		m.resident.shuttingDown || m.confirmKeep || m.confirmRevert || m.decisionOpen || m.feedbackOpen {
		return changed
	}
	prev := m.inspection
	if err := m.session.CheckReview(); err != nil {
		return err
	}
	v := m.session.Live()
	if v.State != core.StateReviewing || v.Phase != prev.phase || v.Review == nil || v.Review.Stale || v.Review.TestStatus == core.TestRunning || v.Conflict {
		return changed
	}
	var cycle *repairCycle
	if m.cycleView() != nil {
		next := *m.cycle
		if !next.sameReader(prev.reader) || !reflect.DeepEqual(next.second, prev.second) || next.phase != prev.phase {
			return changed
		}
		next.view.CheckOnly, next.view.Active, next.view.Pending = true, true, true
		next.view.Stage, next.view.Reason = "inspect", ""
		cycle = &next
	}
	cache := *prev.retry
	cache.results = append([]inspectionResult(nil), cache.results...)
	for i, r := range cache.results {
		if !r.valid {
			cache.results[i] = inspectionResult{}
		}
	}
	run := &inspectionRun{skill: prev.skill, reader: prev.reader, second: prev.second, round: prev.round, session: prev.session, task: prev.task, phase: prev.phase, diff: prev.diff}
	m.cycle = cycle
	m.launchInspection(run, cycle, cache)
	return nil
}

func (m *Model) launchInspection(run *inspectionRun, cycle *repairCycle, cache inspectionRetry) {
	root := m.repoPath
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	run.project = m.practice
	if rev := run.session.Review(); rev != nil {
		run.files = len(rev.Files)
	}
	run.id, run.cancel, run.started = rand.Text(), cancel, time.Now()
	run.view = cache.plan.progress(append([]speaker{run.reader}, run.second...), cache.results)
	if old := m.reviewReport(); old != nil && !old.Running {
		m.lastReport = m.inspection
	}
	m.inspection = run
	go func() {
		defer cancel()
		report := cache.plan.review(ctx, root, cache.language, run, cache.results, func(snapshot link.Inspection) {
			m.mu.Lock()
			if m.inspection == run {
				run.view = snapshot
			}
			m.mu.Unlock()
			m.poke()
		})
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if m.inspection != run || m.currentInspection() == nil {
			m.finishCycle(cycle, "审查已变化，请重新核对")
			return
		}
		if run.session.CheckReview() != nil || !m.readersMatch(run.reader, run.second, run.session.Task()) {
			m.stopInspection()
			m.finishCycle(cycle, "审查已变化，请重新核对")
			return
		}
		run.finished = time.Now()
		if report.Error != "" {
			report.RetryID = run.id
			run.retry = &cache
		}
		run.view = report
		if report.Error != "" {
			m.recordInspection(run, "failed")
		} else {
			m.recordInspection(run, "done")
		}
		m.lastReport = nil
		run.cancel = nil
		if cycle == nil {
			m.recordTask(core.StateReviewing)
			m.scheduleContinuity()
		}
		if cycle != nil {
			m.afterInspection(cycle, run)
		}
	}()
}

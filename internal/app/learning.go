package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"woody/internal/agent"
	"woody/internal/core"
	"woody/internal/learning"
	"woody/internal/link"
	"woody/internal/locale"
)

// Owned by Model.mu. A different project or an interrupted session never
// inherits a live grant, model output or a pending approval.
type projectRuntime struct {
	root, nonce string
	ledger      learning.Ledger
	problem     string
	task        learning.Record
	taskID      string
	trial       *learning.Trial
	binding     string
	cancel      context.CancelFunc
	owner       *link.Device
}

const invalidLedger = "存档损坏或版本不匹配，当前内容未更改"

func (m *Model) openLearning() {
	m.discardTrial()
	m.practice = nil
	if m.repoPath == "" || m.appearancePath == "" {
		return
	}
	root, err := filepath.EvalSymlinks(m.repoPath)
	if err != nil || !filepath.IsAbs(root) {
		return
	}
	p := &projectRuntime{root: root, nonce: rand.Text()}
	m.practice = p
	dir, err := m.privateRoot("learning", false)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		defer dir.Close()
		p.ledger, err = learning.Load(dir, root)
	}
	if err != nil {
		p.problem = invalidLedger
	}
}

func (m *Model) learningCommit(l learning.Ledger, err error) error {
	p := m.practice
	switch {
	case err == nil:
		p.ledger = l
		return nil
	case errors.Is(err, learning.ErrStale), errors.Is(err, learning.ErrBudget):
		if dir, e := m.privateRoot("learning", false); e == nil {
			defer dir.Close()
			if fresh, e := learning.Load(dir, p.root); e == nil {
				p.ledger = fresh
				return changed
			}
		}
	}
	p.problem = invalidLedger
	return errors.New(invalidLedger)
}

func (m *Model) recordRun(r learning.Record) error {
	if m.practice == nil || m.practice.problem != "" {
		return learning.ErrStore
	}
	dir, err := m.privateRoot("learning", true)
	if err != nil {
		return m.learningCommit(learning.Ledger{}, err)
	}
	defer dir.Close()
	return m.learningCommit(learning.Append(dir, m.practice.root, r))
}

// Both initial execution and repair use this lifecycle. Attribute only
// calls from this attempt, even when the same task has several rounds.
func (m *Model) beginExecution() func() {
	project := m.practice
	task := m.session.Task()
	start := time.Now()
	before := 0
	if usage := m.taskUsage(); usage != nil {
		before = usage.Calls
	}
	return func() {
		if project == nil || project != m.practice || task == nil {
			return
		}
		current := m.session.Task()
		if current == nil || current.ID != task.ID {
			return
		}
		calls := 0
		if usage := m.taskUsage(); usage != nil {
			calls = max(0, usage.Calls-before)
		}
		m.recordExecution(start, calls)
	}
}

func (m *Model) recordExecution(start time.Time, calls int) {
	p := m.practice
	if p == nil {
		return
	}
	v := m.session.Live()
	if v.Task == nil {
		return
	}
	r := learning.Record{ID: rand.Text(), Kind: "task", Calls: calls, At: start.Unix(), Millis: elapsedMS(start)}
	switch v.State {
	case core.StateReviewing:
		r.State = "done"
		if v.Review != nil {
			r.Files = len(v.Review.Files)
		}
	case core.StateCancelled, core.StateFailed, core.StateKept, core.StateReverted:
		r.State = string(v.State)
	default:
		return
	}
	if m.recordRun(r) == nil {
		p.taskID, p.task = v.Task.ID, r
	}
}

func elapsedMS(start time.Time) int { return int(min(time.Since(start).Milliseconds(), 1<<31-1)) }

func (m *Model) recordVerdict(st core.State) {
	p := m.practice
	if p == nil || st == core.StateReviewing {
		return
	}
	m.discardTrial()
	if (st == core.StateKept || st == core.StateReverted) && p.task.State == "done" {
		if t := m.session.Task(); t != nil && p.taskID == t.ID {
			p.task.State = string(st)
			m.recordRun(p.task)
		}
	}
}

func (m *Model) activeMethod() string {
	if m.practice == nil || m.practice.problem != "" {
		return ""
	}
	return m.practice.ledger.Active()
}

func (m *Model) recordInspection(r *inspectionRun, state string) {
	if m.practice == nil || r.project != m.practice {
		return
	}
	m.recordRun(learning.Record{ID: r.id, Kind: "review", At: r.started.Unix(), State: state,
		Files: r.files, Calls: int(r.calls.Load()), Millis: elapsedMS(r.started), Skill: r.skill, Findings: len(r.view.Findings)})
}

func reviewInstructions(skill, language string) string {
	prompt := agent.InspectionPrompt
	if s, ok := learning.Lookup(skill); ok {
		prompt += "\n本项目的附加检查（只做假设推演）" + s.Detail + " 先用摘录中的反例尝试推翻假设。仅当能定位真实缺陷时才报告。保持原有审查范围、严重度和 JSON 格式，禁止执行操作。"
	}
	return prompt + "\nLanguage: " + locale.Tag(language)
}

func (m *Model) trialRunning() bool { return m.practice != nil && m.practice.cancel != nil }

func (m *Model) discardTrial() {
	p := m.practice
	if p == nil || p.trial == nil {
		return
	}
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
		p.trial.State = "cancelled"
		m.recordTrial(*p.trial)
	}
	p.trial = nil
	p.binding = ""
	p.owner = nil
}

func (m *Model) recordTrial(t learning.Trial) error {
	return m.recordRun(learning.Record{ID: t.ID, Kind: "trial", Skill: t.B.Skill, State: t.State,
		Files: t.Files, Calls: t.Calls, Millis: t.Millis, Baseline: t.A.Skill, BaseFindings: len(t.A.Findings), Eligible: t.CanAdopt(), Findings: len(t.B.Findings)})
}

func (m *Model) learningBusy() bool {
	return m.resident.shuttingDown || m.opening || m.cycleActive() || m.inspection != nil && m.inspection.cancel != nil ||
		m.confirmKeep || m.confirmRevert || m.decisionOpen || m.feedbackOpen
}

// Bind the approval to the actual reader routes, review and current method.
// Only the opaque digest leaves the host. Progress updates keep it stable.
func (m *Model) learningScope(v core.LiveView) (string, []learning.Reader) {
	p := m.practice
	h := hmac.New(sha256.New, []byte(p.nonce))
	enc := json.NewEncoder(h)
	_ = enc.Encode([]any{v.Phase, v.State, v.Conflict, p.ledger.Active()})
	var readers []learning.Reader
	if v.Task != nil && v.Review != nil && !v.Conflict && !v.Review.Stale && v.Review.TestStatus != core.TestRunning {
		_ = enc.Encode([]any{v.Task.ID, v.Review.Round, v.Review.TestStatus})
		digest := sha256.Sum256([]byte(v.Review.Diff))
		h.Write(digest[:])
		for _, a := range m.own {
			id := "provider:" + a.ID
			if !m.independent(id, v.Task) {
				continue
			}
			s, ok := m.readSpeaker(id)
			if !ok || s.cli != "" || !learning.Supports(s.cfg) {
				continue
			}
			route := s.cfg.Connection()
			u, e := url.Parse(route.Base)
			if e != nil || u.Host == "" {
				continue
			}
			_ = enc.Encode([]any{id, s.name, s.cfg.ModelID, s.cfg.ProviderID, route, os.Getenv(route.KeyEnv)})
			readers = append(readers, learning.Reader{ID: id, Name: scrub(u.Host + " · " + s.cfg.ModelID + " · " + limited(s.name, 48))})
		}
	}
	return hex.EncodeToString(h.Sum(nil)), readers
}

func (m *Model) learningView() *learning.View {
	p := m.practice
	if p == nil {
		return nil
	}
	v := m.session.Live()
	out := &learning.View{Ledger: p.ledger, Used: p.ledger.Used(time.Now()), Skills: learning.Skills(), Problem: p.problem}
	out.Ledger.Quota = nil
	out.Ledger.Records = append([]learning.Record(nil), p.ledger.Records...)
	for i, r := range out.Ledger.Records {
		if r.State == "running" && (p.trial == nil || r.ID != p.trial.ID) && r.At+150 < time.Now().Unix() {
			out.Ledger.Records[i].State = "interrupted"
		}
	}
	if p.problem != "" {
		return out
	}
	scope, readers := m.learningScope(v)
	if v.Review != nil {
		out.Suggested = p.ledger.Suggest(len(v.Review.Files), v.Review.TestStatus == core.TestFailed)
	}
	busy := m.learningBusy()
	out.Busy = busy
	if !busy {
		out.Readers = readers
	}
	var id, state string
	if p.trial != nil {
		t := *p.trial
		id, state = t.ID, t.State
		if scope == p.binding || p.cancel != nil {
			out.Trial = &t
		}
	}
	key, _ := json.Marshal([]any{scope, p.ledger.Revision, busy, id, state})
	sum := sha256.Sum256(key)
	out.Token = hex.EncodeToString(sum[:])
	return out
}

func (m *Model) learningAction(a learning.Action, language string) error {
	return m.applyLearning(a, language, nil)
}

func (m *Model) applyLearning(a learning.Action, language string, owner *link.Device) error {
	view := m.learningView()
	p := m.practice
	if view == nil || view.Token == "" || view.Token != a.Token || m.resident.shuttingDown {
		return changed
	}
	if a.Kind == "cancel" && p.cancel != nil {
		m.discardTrial()
		return nil
	}
	if p.cancel != nil || m.learningBusy() {
		return changed
	}
	if a.Kind == "run" {
		return m.beginTrial(a, language, view, owner)
	}
	evidence := ""
	switch a.Kind {
	case "adopt":
		if view.Trial == nil || !view.Trial.CanAdopt() || view.Trial.B.Skill != a.Skill || m.session.CheckReview() != nil {
			return changed
		}
		evidence = view.Trial.ID
	case "rollback", "disable", "clear":
	default:
		return changed
	}
	dir, err := m.privateRoot("learning", true)
	if err != nil {
		return m.learningCommit(learning.Ledger{}, err)
	}
	defer dir.Close()
	if err = m.learningCommit(learning.Change(dir, p.root, p.ledger.Revision, a, evidence)); err == nil {
		m.discardTrial()
		if a.Kind == "clear" {
			p.task = learning.Record{}
		}
	}
	return err
}

func (m *Model) beginTrial(a learning.Action, language string, view *learning.View, owner *link.Device) error {
	p := m.practice
	budget := learning.Limits(a.Mode)
	if _, ok := learning.Lookup(a.Skill); !ok || a.Skill == p.ledger.Active() || budget.Calls == 0 || view.Used+budget.Calls > learning.DailyLimit {
		return changed
	}
	name := ""
	for _, r := range view.Readers {
		if r.ID == a.Reader {
			name = r.Name
		}
	}
	if name == "" || m.session.CheckReview() != nil {
		return changed
	}
	s, ok := m.readSpeaker(a.Reader)
	if !ok || s.cli != "" {
		return changed
	}
	prepared, err := learning.Prepare(s.cfg)
	if err != nil {
		return changed
	}
	v := m.session.Live()
	if v.Review == nil || m.learningView().Token != a.Token {
		return changed
	}
	root := m.repoPath
	in := prepareInspection(v.Review, root)
	if in.partial || len(in.refs) == 0 {
		return errors.New("差异过大或缺少可定位的文本，未发起对照")
	}
	t := learning.Trial{ID: rand.Text(), Reader: name, Files: len(v.Review.Files), Mode: a.Mode, Budget: budget, State: "running",
		A: learning.Arm{Skill: p.ledger.Active()}, B: learning.Arm{Skill: a.Skill}}
	base, candidate := reviewInstructions(t.A.Skill, language), reviewInstructions(t.B.Skill, language)
	if err = prepared.CheckInput(base, candidate, in.text); err != nil {
		return err
	}
	dir, err := m.privateRoot("learning", true)
	if err != nil {
		return m.learningCommit(learning.Ledger{}, err)
	}
	defer dir.Close()
	if err = m.learningCommit(learning.Reserve(dir, p.root, p.ledger.Revision, learning.Record{
		ID: t.ID, Kind: "trial", State: "running", Baseline: t.A.Skill, Skill: a.Skill, Files: t.Files, Calls: budget.Calls,
	})); err != nil {
		return err
	}

	p.binding, _ = m.learningScope(v)
	deadline := time.Now().Add(time.Duration(budget.Seconds) * time.Second)
	if owner != nil && owner.Expires.Before(deadline) {
		deadline = owner.Expires
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	p.owner = owner
	running := t
	p.trial, p.cancel = &running, cancel
	parse := func(reply string) ([]learning.Finding, error) {
		rows, e := in.parse(reply, root)
		if e != nil {
			return nil, e
		}
		out := make([]learning.Finding, 0, len(rows))
		for _, r := range rows {
			out = append(out, learning.Finding{File: r.File, Severity: r.Severity, Line: r.Line, Reason: r.Reason, Fix: r.Fix})
		}
		return out, nil
	}
	go func() {
		defer cancel()
		progress := func(calls int) {
			m.mu.Lock()
			if m.practice == p && p.trial == &running {
				if !m.currentTrial() || calls == 3 && m.session.CheckReview() != nil {
					cancel()
				} else {
					running.Calls = calls
				}
			}
			m.mu.Unlock()
			m.poke()
		}
		result, _ := prepared.Compare(ctx, t, base, candidate, in.text, parse, progress)
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if m.practice != p || p.trial != &running {
			return
		}
		if !m.currentTrial() || m.session.CheckReview() != nil {
			m.discardTrial()
			return
		}
		p.cancel = nil
		p.owner = nil
		if m.recordTrial(result) != nil {
			p.trial = nil
			return
		}
		p.trial = &result
	}()
	return nil
}

func (m *Model) currentTrial() bool {
	p := m.practice
	if p.owner != nil && !p.owner.CanReceiveDraft() {
		return false
	}
	scope, _ := m.learningScope(m.session.Live())
	return scope == p.binding && !m.resident.shuttingDown
}

package core

import (
	"errors"
	"strings"

	"woody/internal/baseline"
)

// Each checkpoint is immutable. Saving one does not imply a keep decision.
type checkpoint struct {
	base, exit   baseline.Baseline
	task         Task
	review       Review
	instructions string
}

func (s *Session) reviewReady() error {
	if s.state != StateReviewing || s.review == nil || s.review.TestStatus == TestRunning || s.exitSnap == nil {
		return ErrState
	}
	if s.traceLost || len(s.runClashes) != 0 {
		return ErrConflictGate
	}
	return s.checkSnapshot()
}

// Revise stages feedback under the same task ID. Confirm remains the only
// entry point that starts a writable process.
func (s *Session) Revise(feedback string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reviewReady(); err != nil {
		return err
	}
	if strings.TrimSpace(feedback) == "" {
		return errors.New("请填写修改意见")
	}
	s.stageRevision(feedback)
	return nil
}

// Caller holds mu. Automated evidence stays out of the original user goal.
func (s *Session) stageRevision(feedback string) {
	s.history = append(s.history, checkpoint{s.base, *s.exitSnap, *s.task, *s.review, s.instructions})
	s.task.TrialAgent = nil
	if feedback != "" {
		s.task.Description += "\n\n审查反馈 · " + feedback
	}
	s.task.Plan = "根据反馈继续修改并重新验证"
	s.task.Steps = []string{"edit"}
	if !s.verification.Skip {
		s.task.Steps = append(s.task.Steps, "go-test")
	}
	s.task.Writeback = Writeback{Status: string(StatePlanned), Decision: DecisionPending}
	s.phaseID = newID()
	s.state = StatePlanned
	s.observe("继续修改", "done", "")
	s.emitLocked("task.revised", map[string]any{"task_id": s.task.ID, "round": len(s.history) + 1})
	s.review = nil
}
func (s *Session) hasPrevious() bool { return len(s.history) > 0 }
func (s *Session) popReview() {
	i := len(s.history) - 1
	cp := s.history[i]
	s.history[i] = checkpoint{}
	s.history = s.history[:i]
	s.phaseID = newID()
	s.task = &cp.task
	s.review = &cp.review
	s.instructions = cp.instructions
	s.base = cp.base
	s.exitSnap = &cp.exit
	s.runClashes = nil
	s.traceLost = false
	s.failure = nil
	s.cancelled = nil
	s.state = StateReviewing
}
func (s *Session) PreviousReview() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasPrevious() {
		return ErrState
	}
	if s.state == StatePlanned {
		s.popReview()
		return nil
	}
	if err := s.reviewReady(); err != nil {
		return err
	}
	cp := s.history[len(s.history)-1]
	rep, err := baseline.RestoreKeeping(s.repo, cp.exit, s.exitSnap, nil)
	if err != nil {
		return err
	}
	if !rep.Restored {
		return ErrConflictGate
	}
	s.popReview()
	return nil
}

// HasAccepted reports whether the user has already kept part of the task.
func (s *Session) HasAccepted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accepted
}

// SupportsHunks distinguishes a pure insertion into an existing file from
// a newly created file. Counts in the displayed patch cannot tell them apart.
func (s *Session) SupportsHunks(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateReviewing || s.exitSnap == nil {
		return false
	}
	old, existed := s.base.Files[name]
	next, exists := s.exitSnap.Files[name]
	return existed && exists && !old.IsLink && !next.IsLink
}

// DecideChange moves an accepted change into the protected baseline, or
// reverses a rejected change on disk. Future undo covers only pending edits.
func (s *Session) DecideChange(name string, hunk int, accept bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reviewReady(); err != nil {
		return err
	}
	valid := false
	for _, f := range s.review.Files {
		if f == name {
			valid = true
		}
	}
	if !valid {
		return ErrState
	}
	target, err := baseline.SelectChange(s.base, *s.exitSnap, name, hunk, accept)
	if err != nil {
		return err
	}
	if accept {
		s.base = target
		s.accepted = true
	} else {
		rep, err := baseline.RestoreKeeping(s.repo, target, s.exitSnap, nil)
		if err != nil {
			return err
		}
		if !rep.Restored {
			return ErrConflictGate
		}
		s.exitSnap = &target
		s.review.TestStatus = TestIdle
		s.review.OutputTail = "代码已变化，请重新运行测试"
		s.task.Writeback.TestExitCode = nil
	}
	s.history = nil
	s.phaseID = newID()
	s.task.BaselineID = s.base.ID
	diff, files, err := baseline.DiffSnapshots(s.base, *s.exitSnap)
	if err != nil {
		return err
	}
	s.review.Files = files
	s.review.Diff = diff
	s.review.RoundDiff = ""
	s.review.RoundFiles = nil
	s.review.Round = 1
	s.task.Writeback.DiffSummary = summarize(files)
	if len(files) == 0 {
		if s.accepted {
			s.state = StateKept
			s.task.Writeback.Decision = DecisionKept
		} else {
			s.state = StateReverted
			s.task.Writeback.Decision = DecisionReverted
		}
		s.task.Writeback.Status = string(s.state)
	}
	s.emitLocked("changes.selected", map[string]any{"task_id": s.task.ID, "file": name, "hunk": hunk, "accepted": accept})
	return nil
}

// A failed follow-up that rolled back cleanly may be resumed at its
// previous review, without rerunning the agent or losing that review.
func (s *Session) resumeOnFailure() {
	if !s.hasPrevious() || s.conflictGate {
		return
	}
	if s.state != StateFailed && s.state != StateCancelled {
		return
	}
	prev := s.history[len(s.history)-1]
	if ok, _ := baseline.BaselineEqual(s.repo, prev.exit); !ok {
		return
	}
	note := "本轮已取消，已返回上轮审查。"
	if s.failure != nil {
		note = "本轮失败，已返回上轮审查。" + s.failure.TechnicalDetail
	}
	s.popReview()
	s.review.Notice = note
}

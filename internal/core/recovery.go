package core

import (
	"errors"
	"strings"

	"woody/internal/agent"
	"woody/internal/baseline"
)

const maxReviewRounds = 100

// ReviewSave stores the chain backwards from the exact on-disk result.
// Instructions, attachments, model output, test commands and logs are not
// replayed from storage. The user chooses their project test settings locally.
type ReviewSave struct {
	Branch, Head, Exit string
	Accepted           bool
	Rounds             []SavedRound
}

type SavedRound struct {
	Task   Task
	Before baseline.Delta
}

func (s *Session) gitPosition() (string, string, error) {
	branch, err := git(s.repo, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", "", err
	}
	head, err := git(s.repo, "rev-parse", "HEAD")
	return strings.TrimSpace(branch), strings.TrimSpace(head), err
}

func (s *Session) SaveReview() (ReviewSave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reviewReady(); err != nil {
		return ReviewSave{}, err
	}
	if len(s.history) >= maxReviewRounds {
		return ReviewSave{}, errors.New("审查超过 100 轮，无法保存")
	}
	branch, head, err := s.gitPosition()
	if err != nil {
		return ReviewSave{}, err
	}
	save := ReviewSave{Branch: branch, Head: head, Exit: s.exitSnap.ID, Accepted: s.accepted}
	before := s.base
	for i := 0; i <= len(s.history); i++ {
		task, exit := *s.task, *s.exitSnap
		if i < len(s.history) {
			task, exit = s.history[i].task, s.history[i].exit
		}
		delta, err := baseline.ChangesSince(before, exit)
		if err != nil {
			return ReviewSave{}, err
		}
		task.Source.ContextRefs = nil
		task.Writeback = Writeback{}
		save.Rounds = append(save.Rounds, SavedRound{task, delta})
		before = exit
	}
	return save, nil
}

// ResumeReview verifies the current checkout and all rounds before publishing
// any state. It cannot run the agent, execute a command from a save or edit files.
func (s *Session) ResumeReview(save ReviewSave, project string, spec agent.Verification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateRepoOpen || s.conflictGate || s.agent == nil {
		return ErrState
	}
	invalid := errors.New("审查存档与当前项目或执行成员不匹配")
	n := len(save.Rounds)
	if n == 0 || n > maxReviewRounds {
		return invalid
	}
	branch, head, err := s.gitPosition()
	if err != nil || branch != save.Branch || head != save.Head {
		return errors.New("分支或提交已变化，请先核对原来的 Git 版本")
	}
	exit, err := baseline.CaptureBaseline(s.repo)
	if err != nil || exit.ID != save.Exit {
		return errors.New("工作区已变化，无法恢复审查。现有文件未改动")
	}
	rounds := make([]checkpoint, n)
	base := exit
	for i := n - 1; i >= 0; i-- {
		saved := save.Rounds[i]
		task := saved.Task
		if task.ID == "" || task.ID != save.Rounds[0].Task.ID || task.ProjectID != project || task.AgentRef.ID != s.agentRef.ID || task.AgentRef.Kind != s.agentRef.Kind {
			return invalid
		}
		rounds[i].task = task
		rounds[i].exit = base
		base, err = saved.Before.Rebuild(base)
		if err != nil {
			return err
		}
	}
	for i := range rounds {
		cp := &rounds[i]
		if cp.task.BaselineID != base.ID {
			return invalid
		}
		cp.base = base
		diff, files, err := baseline.DiffSnapshots(base, cp.exit)
		if err != nil {
			return err
		}
		cp.review = Review{Round: i + 1, Diff: diff, Files: files, TestCommand: spec.Label(), TestStatus: TestIdle, Notice: "已恢复审查。请重新验证，继续修改时请补充必要上下文。"}
		if i > 0 {
			cp.review.RoundDiff, cp.review.RoundFiles, err = baseline.DiffSnapshots(rounds[i-1].exit, cp.exit)
			if err != nil {
				return err
			}
		}
		cp.task.Writeback = Writeback{Status: string(StateReviewing), Decision: DecisionPending, DiffSummary: summarize(files)}
	}
	if ok, _ := baseline.BaselineEqual(s.repo, exit); !ok {
		return errors.New("恢复期间工作区发生变化，已停止恢复")
	}
	s.history = rounds
	s.popReview()
	s.accepted = save.Accepted
	s.verification = spec
	s.emitLocked("review.resumed", map[string]any{"task_id": s.task.ID, "round": n})
	return nil
}

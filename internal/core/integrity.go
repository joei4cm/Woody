package core

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"

	"woody/internal/baseline"
)

var ErrReviewChanged = errors.New("工作区有额外修改，为保护你的编辑已暂停此操作，请先核对文件")

// Never allow an old test result to attest to a newer worktree. A
// second edit invalidates even the confirmation to protect those files.
func (s *Session) checkSnapshot() error {
	cur, err := baseline.CaptureBaseline(s.repo)
	if err == nil && cur.ID == s.exitSnap.ID && !s.review.Stale {
		return nil
	}
	if err != nil || cur.ID != s.staleID || !s.review.Stale {
		s.staleID = ""
		s.review.Stale = true
		s.review.TestStatus = TestIdle
		s.review.ExitCode = 0
		s.review.OutputTail = ""
		s.task.Writeback.TestExitCode = nil
		s.phaseID = newID()
		s.review.Notice = ""
		if err == nil {
			s.staleID = cur.ID
			_, names := baseline.ProtectExternal(s.base, *s.exitSnap, cur)
			if len(names) > 0 {
				s.review.Notice = strings.Join(names[:min(6, len(names))], " · ")
			}
		}
	}
	return ErrReviewChanged
}

// CheckReview is called at the boundary of a new read-only review request.
func (s *Session) CheckReview() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reviewReady()
}

// ProtectEdits requires an explicit decision. Do not absorb an external
// edit into the agent diff or allow an earlier round to undo it.
func (s *Session) ProtectEdits() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateReviewing || s.review == nil || !s.review.Stale || s.exitSnap == nil || s.traceLost || len(s.runClashes) != 0 {
		return ErrState
	}
	cur, err := baseline.CaptureBaseline(s.repo)
	if err != nil || cur.ID != s.staleID {
		return s.checkSnapshot()
	}
	base, _ := baseline.ProtectExternal(s.base, *s.exitSnap, cur)
	diff, files, err := baseline.DiffSnapshots(base, cur)
	if err != nil {
		return err
	}
	s.base = base
	s.exitSnap = &cur
	s.phaseID = newID()
	s.staleID = ""
	s.task.BaselineID = base.ID
	s.task.Writeback.DiffSummary = summarize(files)
	s.review = &Review{Round: 1, Files: files, Diff: diff, TestStatus: TestIdle, TestCommand: s.verification.Label()}
	s.history = nil
	return nil
}

// StopRetest never cancels a writer or undoes the candidate under review.
func (s *Session) StopRetest() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StateReviewing || s.testCancel == nil {
		return ErrState
	}
	s.testCancel()
	return nil
}

// ReviewDrift is a bounded early warning for visible reviews. It is never
// an authorization check. Mutations always recheck the entire snapshot.
// Do not hold the session lock while probing the filesystem.
func (s *Session) ReviewDrift() bool {
	s.mu.Lock()
	if s.state != StateReviewing || s.review == nil || s.review.Stale || s.review.TestStatus == TestRunning || s.exitSnap == nil {
		s.mu.Unlock()
		return false
	}
	names, snap, repo := s.review.Files, s.exitSnap, s.repo
	s.mu.Unlock()
	root, err := os.OpenRoot(repo)
	if err != nil {
		return true
	}
	defer root.Close()
	budget := 8 << 20
	for _, name := range names[:min(len(names), 256)] {
		stored, exists := snap.Files[name]
		stat, e := root.Lstat(name)
		if !exists && os.IsNotExist(e) {
			continue
		}
		if !exists || e != nil || stored.IsLink != (stat.Mode()&os.ModeSymlink != 0) {
			return true
		}
		if stored.IsLink {
			if dst, err := root.Readlink(name); err != nil || dst != stored.Symlink {
				return true
			}
			continue
		}
		if !stat.Mode().IsRegular() || stat.Size() != int64(len(stored.Content)) {
			return true
		}
		if len(stored.Content) > budget {
			continue
		}
		budget -= len(stored.Content)
		f, err := root.Open(name)
		if err != nil {
			return true
		}
		data, err := io.ReadAll(io.LimitReader(f, stat.Size()+1))
		f.Close()
		if err != nil || !bytes.Equal(data, stored.Content) {
			return true
		}
	}
	return false
}

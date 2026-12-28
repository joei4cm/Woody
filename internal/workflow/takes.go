package workflow

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"time"
)

// Trials form disjoint adjacent pairs. The serial prefix produces both
// keyframes exactly once. A cut is a barrier and retains playback order.
func (r Routine) TrialPair(i int) bool {
	// Recompute from the start so a resumed second take never steals
	// the next pair's first slot.
	for j := 0; j <= i && j+1 < len(r.Steps); j++ {
		if r.canPair(j) {
			if j == i {
				return true
			}
			j++
		}
	}
	return false
}

func (r Routine) canPair(i int) bool {
	if r.Trial.B > 0 && r.Trial.B == i+2 || !r.Wired || i < 0 || i+1 >= len(r.Steps) {
		return false
	}
	a, b := r.Steps[i], r.Steps[i+1]
	if a.Tool != "video" || b.Tool != "video" || a.Model == b.Model {
		return false
	}
	if len(a.Inputs) == 0 || len(b.Inputs) == 0 {
		return len(a.Inputs) == len(b.Inputs) && a.Sampling.Continuity.Prompt(a.Text) == b.Sampling.Continuity.Prompt(b.Text)
	}
	return a.Inputs[0] == b.Inputs[0]
}

// Completed counts delivered steps even when the second take finishes first.
// Cursor is reserved for dependency ordering and resumable execution.
func (r Routine) Completed() int {
	count := 0
	for _, s := range r.Steps {
		if s.Output != "" {
			count++
		}
	}
	return count
}

func (r Routine) HasUnconfirmed() bool {
	return slices.ContainsFunc(r.Steps, func(s Step) bool { return s.Submitting })
}

func finishNode(dir *os.Root, r *Routine, i int, name string) {
	s := &r.Steps[i]
	s.Output, s.Pending, s.Submitting = name, nil, false
	if r.CacheScope != "" {
		s.CacheResult.Created = time.Now().UTC()
		s.CacheResult.Name, s.CacheResult.Digest, s.CacheResult.Owner = name, s.Digest, r.CacheOwner
		if st, err := dir.Lstat(name); err == nil {
			s.CacheResult.Bytes = st.Size()
		}
	}
}

// Persist intent before either submission. Each worker owns its snapshot,
// and only a serialized commit can update the shared plan or its journal.
// A missing receipt on either side always requires manual reconciliation.
func runPair(ctx context.Context, dir *os.Root, r *Routine, i int, engine Media, cache Cache, models *modelVersions, save func(Routine) error) error {
	var jobs []int
	for j := i; j <= i+1; j++ {
		s := &r.Steps[j]
		if s.Output != "" {
			continue
		}
		if cache.reuse(ctx, dir, r, j, models) {
			continue
		}
		jobs = append(jobs, j)
	}
	if _, err := r.reserveCloud(jobs...); err != nil {
		return err
	}
	for _, j := range jobs {
		r.Steps[j].Submitting = r.Steps[j].Pending == nil
	}
	if err := save(*r); err != nil {
		return errors.Join(ErrStore, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var group sync.WaitGroup
	var failures [2]error
	snapshot := *r
	snapshot.Steps = slices.Clone(r.Steps)
	for _, j := range jobs {
		group.Go(func() {
			local := snapshot
			local.Steps = slices.Clone(snapshot.Steps)
			s := &local.Steps[j]
			checkpoint := func() error {
				mu.Lock()
				defer mu.Unlock()
				s.Submitting = s.Pending == nil && s.Output == ""
				r.Steps[j] = *s
				if err := save(*r); err != nil {
					cancel()
					return errors.Join(ErrStore, err)
				}
				return nil
			}
			name, err := execute(ctx, dir, &local, j, engine, checkpoint)
			if err == nil {
				finishNode(dir, &local, j, name)
			}
			failures[j-i] = errors.Join(err, checkpoint())
		})
	}
	group.Wait()
	for j, err := range failures {
		r.recordFault(i+j, err)
	}
	return errors.Join(failures[:]...)
}

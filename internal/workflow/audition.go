package workflow

import (
	"context"
	"os"
	"slices"
)

// One-based ordinals are bound to the approved graph, never arbitrary inputs.
type TrialChoice struct {
	Node  int
	Judge string
}
type Trial struct {
	A, B, Pick               int
	Grades                   [2]Quality
	Requested, Claimed, Used bool
}

func (r Routine) TrialTarget() int {
	if !r.Wired || r.Trial != (Trial{}) || len(r.Steps) == 0 || len(r.Steps) >= MaxIdeas*2+1 {
		return 0
	}
	if _, n, _ := r.CloudNodes(); n != 0 {
		return 0
	}
	target, count, total := 0, 0, 0
	for i, s := range r.Steps {
		if s.Output != "" || s.Submitting || s.Pending != nil {
			return 0
		}
		total += len(s.Sampling.Continuity.Prompt(s.Text))
		if s.Tool == "video" {
			count++
			if target == 0 {
				target = i + 1
			}
		}
		if s.Tool == "join" {
			target = 0
			for _, k := range s.Inputs {
				if k < 0 || k >= i || r.Steps[k].Tool != "video" {
					return 0
				}
				if r.Steps[k].Trim.Track.Width == 0 {
					target = k + 1
					break
				}
			}
		}
	}
	if target == 0 || count >= MaxIdeas {
		return 0
	}
	s := r.Steps[target-1]
	if total+len(s.Sampling.Continuity.Prompt(s.Text)) > 48000 {
		return 0
	}
	return target
}

func (r *Routine) StartTrial(node int, delegate bool) error {
	if node <= 0 || r.TrialTarget() != node {
		return ErrPlan
	}
	pos := len(r.Steps)
	if r.Steps[pos-1].Tool == "join" {
		pos--
	}
	r.Steps = slices.Clone(r.Steps)
	r.Steps[node-1].Sampling.Pin()
	alt := r.Steps[node-1]
	alt.Sampling.Seed = 1 + alt.Sampling.Seed%((1<<52)-1)
	r.Steps = slices.Insert(r.Steps, pos, alt)
	r.Trial = Trial{A: node, B: pos + 1, Requested: delegate}
	return nil
}

func (r Routine) validTrial() bool {
	t := r.Trial
	if t == (Trial{}) {
		return true
	}
	end := len(r.Steps)
	if end > 0 && r.Steps[end-1].Tool == "join" {
		end--
	}
	if !r.Wired || t.A <= 0 || t.B <= t.A || t.B != end || t.Pick != 0 && t.Pick != t.A && t.Pick != t.B {
		return false
	}
	a, b := r.Steps[t.A-1], r.Steps[t.B-1]
	_, n, _ := r.CloudNodes()
	return n == 0 && a.Tool == "video" && a.Idea == b.Idea && a.Model == b.Model && slices.Equal(a.Inputs, b.Inputs)
}

type judgeKey struct{}
type Judge func(context.Context, [2]Quality) string

func WithJudge(ctx context.Context, fn Judge) context.Context {
	return context.WithValue(ctx, judgeKey{}, fn)
}

func (r *Routine) chooseTake(ctx context.Context, dir *os.Root, save func() error) error {
	t := &r.Trial
	if t.A == 0 || t.Pick != 0 {
		return nil
	}
	if !r.validTrial() {
		return ErrPlan
	}
	for i, node := range []int{t.A, t.B} {
		s := r.Steps[node-1]
		if s.Output == "" {
			return ErrOutput
		}
		t.Grades[i] = Assess(ctx, dir, s)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	a, b := t.Grades[0], t.Grades[1]
	winner := t.A
	if a.Samples > 0 && b.Samples > 0 {
		if b.Risk() < a.Risk() {
			winner = t.B
		}
		if judge, ok := ctx.Value(judgeKey{}).(Judge); ok && judge != nil && t.Requested && !t.Claimed {
			t.Claimed = true
			if err := save(); err != nil {
				return err
			}
			// A judge can protect an intentional shot. It cannot promote a riskier
			// or technically indistinguishable alternative.
			switch judge(ctx, t.Grades) {
			case "A":
				t.Used = true
				winner = t.A
			case "B":
				if b.Risk() < a.Risk() {
					t.Used = true
					winner = t.B
				}
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	t.Pick = winner
	if winner == t.B && len(r.Steps) > t.B {
		join := &r.Steps[t.B]
		join.Inputs = slices.Clone(join.Inputs)
		for i, p := range join.Inputs {
			if p == t.A-1 {
				join.Inputs[i] = t.B - 1
			}
		}
	}
	return save()
}

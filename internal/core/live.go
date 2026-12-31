package core

import "woody/internal/agent"

// LiveView is a coherent read of one phase, for projecting UI state.
// It stays on the host. In particular never serialize the raw task or review.
type LiveView struct {
	Revision             bool
	Phase                string
	State                State
	Cancelling, Conflict bool
	Branch               string
	Task                 *Task
	Verification         agent.Verification
	Status               map[string]string
	Review               *Review
}

func (s *Session) Live() LiveView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := LiveView{Revision: s.hasPrevious(), Phase: s.phaseID, State: s.state, Cancelling: s.cancelling, Conflict: s.conflictGate, Branch: s.repoInfo.Branch, Verification: s.verification}
	if s.task != nil {
		t := *s.task
		v.Task = &t
		v.Status = map[string]string{}
		for i := len(s.events) - 1; i >= 0; i-- {
			e := s.events[i]
			if e.Name == "task.started" || e.Name == "task.revised" {
				break
			}
			if e.Name == "task.step_updated" && e.Data["task_id"] == t.ID {
				id, _ := e.Data["step_id"].(string)
				if _, ok := v.Status[id]; !ok {
					v.Status[id], _ = e.Data["status"].(string)
				}
			}
		}
	}
	if s.review != nil && s.state == StateReviewing {
		r := *s.review
		v.Review = &r
	}
	return v
}

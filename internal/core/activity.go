package core

import (
	"slices"
	"time"
)

// A bounded history separate from the deduplicated ownership events.
// Store only labels and explicit observation metadata, never tool payloads.
type Activity struct {
	Name, Status, Detail string
	Started, Finished    time.Time
}

func (s *Session) observe(name, status, detail string) {
	now := s.clock()
	if len(name) > 240 {
		name = "步骤"
	}
	if len(detail) > 512 {
		detail = ""
	}
	if status != "started" {
		for i := len(s.activity) - 1; i >= 0; i-- {
			p := &s.activity[i]
			if p.Name == name && p.Status == "started" {
				p.Status, p.Finished = status, now
				if detail != "" {
					p.Detail = detail
				}
				return
			}
		}
	}
	item := Activity{Name: name, Status: status, Detail: detail, Started: now}
	if status != "started" {
		item.Finished = now
	}
	s.addActivity(item)
}

// RecordInspection retains the completed read-only step when the live report
// is retired to start a repair or a recheck. Never retain suggestions in timeline metadata.
func (s *Session) RecordInspection(phase, name string, start, end time.Time, failed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == StateReviewing && s.phaseID == phase && len(name) <= 512 {
		status := "done"
		if failed {
			status = "failed"
		}
		s.addActivity(Activity{Name: "独立复核", Detail: name, Status: status, Started: start, Finished: end})
	}
}

func (s *Session) addActivity(item Activity) {
	if len(s.activity) == 64 {
		copy(s.activity, s.activity[1:])
		s.activity = s.activity[:63]
	}
	s.activity = append(s.activity, item)
}

func (s *Session) Activity() []Activity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.activity)
}

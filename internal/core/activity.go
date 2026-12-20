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

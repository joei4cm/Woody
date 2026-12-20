package app

import (
	"context"
	"sync"

	"woody/internal/link"
	"woody/internal/provider"
)

// One meter per task. Workers can finish in parallel, even after cancellation.
// Capture a pointer in the request context rather than looking up the current task.
type runMeter struct {
	id     string
	mu     sync.Mutex
	totals link.TaskUsage
}

func (r *runMeter) context() context.Context {
	return provider.ObserveUsage(context.Background(), r.add)
}
func (r *runMeter) add(u provider.Usage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.totals.Calls++
	if u.Reported && u.Used > 0 {
		r.totals.Reported++
		r.totals.Tokens += u.Used
		if u.Priced {
			r.totals.Priced++
			r.totals.Cost += u.Cost
		}
	}
}
func (m *Model) taskUsage() *link.TaskUsage {
	r := m.meter
	if r == nil {
		return nil
	}
	if t := m.session.Task(); t == nil || t.ID != r.id {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.totals.Calls == 0 {
		return nil
	}
	v := r.totals
	return &v
}

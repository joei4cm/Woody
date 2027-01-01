package arena

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"time"

	"woody/internal/learning"
)

const (
	maxHistory = 64
	// Includes 30 seconds to deliver a terminal result after a 5-minute run.
	leaseSeconds = 330
)

var (
	ErrBudget = learning.ErrBudget
	ErrStore  = learning.ErrStore
	ErrStale  = learning.ErrStale
	runID     = regexp.MustCompile("^[A-Z2-7]{26}$")
)

type fileLedger struct {
	Schema  int
	Project string // digest of canonical project root
	Ledger  Ledger
}

// Only parsed, independent reviews can supply a score. Cancelled or invalid
// runs may have partial evidence but are never used for automatic selection.
func (r Record) validReview() bool {
	if r.RelayFrom != "" && (r.Route.RevisionOf == "" || !routeKey.MatchString(r.RelayFrom) || r.RelayFrom == r.Route.Key || r.RelayFrom == r.Route.Reviewer) {
		return false
	}
	if r.Route.Strategy != "autonomous" {
		return r.Route.Reviewer == "" && !r.Reviewed && !r.Approved && r.Quality == 0 && r.Tools == 0
	}
	if !validKind(r.TaskKind) || r.Route.ViaCLI != (r.Harness != "") {
		return false
	}
	turns := r.Calls
	if r.Reviewed {
		turns--
		if r.Tools == 0 || r.Quality < 0 || r.Quality > 100 || r.Approved && r.Quality < MinQuality {
			return false
		}
	} else if r.Approved || r.Quality != 0 || (r.State == "failed" && r.Calls >= r.Route.Calls) {
		return false
	}
	if r.Tools < 0 || r.Tools > min(turns, r.Route.Calls-1) || r.Repairs > max(0, r.Tools-1) {
		return false
	}
	return (r.State != "passed" || r.Approved) && (r.State != "failed" || !r.Approved)
}

func (r Record) valid() bool {
	if !r.validTags() || !r.validReview() || !runID.MatchString(r.ID) || !validFamily(r.Family) || !r.Route.valid() || r.At <= 0 ||
		min(r.Cost, r.Calls, r.Repairs, r.Millis) < 0 || r.Cost > r.Route.Limit || r.Calls > r.Route.Calls ||
		r.Repairs > max(0, r.Calls-1) || r.Millis > leaseSeconds*1000 {
		return false
	}
	switch r.State {
	case "running", "interrupted":
		return r.Cost == 0 && r.Calls == 0 && r.Millis == 0 && !r.Estimated
	case "passed", "failed":
		return r.Cost > 0 && r.Calls > 0 && (r.Route.Strategy == "autonomous" || r.Repairs == r.Calls-1)
	case "cancelled", "invalid":
		return true
	}
	return false
}

// The reservation lives on every record, including abandoned attempts.
// Since every attempt debits at least one call, at most DailyCalls entries
// can be current. Keeping the newest 64 cannot evict any active debit.
func (l Ledger) valid() bool {
	if len(l.Records) == 0 || len(l.Records) > maxHistory || l.Revision < uint64(len(l.Records)) {
		return false
	}
	seen := map[string]bool{}
	children := map[string]Record{}
	engines := map[string]string{}
	for i, r := range l.Records {
		if !r.valid() || seen[r.ID] || i > 0 && (r.State == "running" || r.At > l.Records[i-1].At) {
			return false
		}
		// The parent may already have aged out of a full bounded journal.
		if child, ok := children[r.ID]; ok {
			if !r.acceptsRevision(child) {
				return false
			}
			delete(children, r.ID)
		}
		if id := r.Route.RevisionOf; id != "" {
			if _, ok := children[id]; ok || seen[id] || id == r.ID {
				return false
			}
			children[id] = r
		}
		// Each route key commits to one engine, including its image digest.
		if engine, ok := engines[r.Route.Key]; ok && engine != r.Harness {
			return false
		}
		engines[r.Route.Key] = r.Harness
		// Reviewers are direct API members. A key already bound to a CLI
		// must never appear as a reviewer, in either chronological order.
		if key := r.Route.Reviewer; key != "" {
			if engines[key] != "" {
				return false
			}
			engines[key] = ""
		}
		seen[r.ID] = true
	}
	calls, cost := l.Used(time.Unix(l.Records[0].At, 0))
	return (len(children) == 0 || len(l.Records) == maxHistory) && calls <= DailyCalls && cost <= DailyCost
}

// Holding the same cross-process lock for validation, recovery, debit and
// publication prevents overlapping confirmations from two paired devices.
// Invalid files fail closed, never resetting a potentially live budget.
func journal(dir *os.Root, project string, edit func(*Ledger, int64) error) (Ledger, error) {
	f := fileLedger{Schema: 1, Project: fmt.Sprintf("%x", sha256.Sum256([]byte(project)))}
	err := learning.WithJournal(dir, project, func(data []byte) ([]byte, error) {
		if data != nil {
			var old fileLedger
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if dec.Decode(&old) != nil || dec.Decode(new(any)) != io.EOF || old.Schema != f.Schema || old.Project != f.Project || !old.Ledger.valid() {
				return nil, ErrStore
			}
			f = old
		}
		l := &f.Ledger
		now := time.Now().Unix()
		if len(l.Records) > 0 && l.Records[0].State == "running" && l.Records[0].At <= now-leaseSeconds {
			l.Records[0].State = "interrupted"
		} else if edit == nil {
			return nil, nil
		}
		if edit != nil {
			if e := edit(l, now); e != nil {
				return nil, e
			}
		}
		l.Revision++
		if !l.valid() {
			return nil, ErrStale
		}
		return json.Marshal(f)
	})
	if err != nil {
		return Ledger{}, err
	}
	return f.Ledger, nil
}

func Load(dir *os.Root, project string) (Ledger, error) { return journal(dir, project, nil) }

// A change of executor is explicit. It cannot also change the judge,
// subject, verification family or maximum financial exposure.
func (old Record) acceptsRevision(r Record) bool {
	if old.State != "failed" || !old.Reviewed || old.Approved || old.Route.RevisionOf != "" ||
		old.Family != r.Family || old.TaskKind != r.TaskKind || old.Route.Limit < r.Route.Limit ||
		old.Route.Strategy != "autonomous" || old.Route.Reviewer != r.Route.Reviewer {
		return false
	}
	if r.RelayFrom != "" {
		return r.RelayFrom == old.Route.Key && old.Route.Key != r.Route.Key
	}
	return old.Harness == r.Harness && old.Route.Key == r.Route.Key
}

// Only a rejected, independently reviewed candidate can be returned, once.
// Cancellation and interruption still consume this opportunity.
func (l Ledger) canRevise(r Record) bool {
	id := r.Route.RevisionOf
	found := false
	for _, old := range l.Records {
		if old.Route.RevisionOf == id {
			return false
		}
		if old.ID == id {
			found = old.acceptsRevision(r)
		}
	}
	return found
}

// Reserve stamps the start time and commits the full debit before a sandbox
// or model is invoked. A clock rollback cannot reorder or evict live quotas.
func Reserve(dir *os.Root, project string, rev uint64, r Record) (Ledger, error) {
	return journal(dir, project, func(l *Ledger, now int64) error {
		r.At = now
		if rev != l.Revision || r.State != "running" || !r.valid() || slices.ContainsFunc(l.Records, func(old Record) bool { return old.ID == r.ID || old.State == "running" || old.At > now }) {
			return ErrStale
		}
		if r.Route.RevisionOf != "" && !l.canRevise(r) {
			return ErrStale
		}
		calls, cost := l.Used(time.Unix(now, 0))
		if calls+r.Route.Calls > DailyCalls || cost+r.Route.Limit > DailyCost {
			return ErrBudget
		}
		l.Records = slices.Insert(l.Records[:min(len(l.Records), maxHistory-1)], 0, r)
		return nil
	})
}

// Finish can only seal the outstanding reservation. Model output never
// controls the identity, tariff, strategy or time of a recorded outcome.
func Finish(dir *os.Root, project string, r Record) (Ledger, error) {
	return journal(dir, project, func(l *Ledger, _ int64) error {
		if len(l.Records) == 0 {
			return ErrStale
		}
		old := l.Records[0]
		if old.State != "running" || r.State == "running" || r.State == "interrupted" || old.ID != r.ID || old.Family != r.Family ||
			old.RelayFrom != r.RelayFrom || old.Harness != r.Harness || old.TaskKind != r.TaskKind || old.Route != r.Route {
			return ErrStale
		}
		r.At = old.At
		if r.Calls > 0 && r.Cost == 0 {
			r.Cost, r.Estimated = r.Route.Limit, true
		}
		if !r.valid() {
			return ErrStale
		}
		l.Records[0] = r
		return nil
	})
}

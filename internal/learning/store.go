package learning

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"sync"
	"time"
)

const (
	DailyLimit    = 12
	maxRecords    = 32
	maxVersions   = 24
	maxLedgerSize = 64 << 10
	// The longest trial runs for 120 seconds. Allow for terminal bookkeeping.
	trialLease = 150 * time.Second
)

var (
	ErrBudget = errors.New("learning call budget exhausted")
	ErrStale  = errors.New("learning state changed")
	ErrStore  = errors.New("learning ledger unavailable")
	recordID  = regexp.MustCompile(`^[A-Z0-9]{26}$`)
	storeMu   sync.Mutex
)

// Charge tracks reservations, even after interruption, cancellation, eviction
// or clearing history. No user data or request identifiers are needed.
type Charge struct {
	At    int64
	Calls int
}

func (l Ledger) Used(now time.Time) int {
	used := 0
	for _, q := range l.Quota {
		if q.At > now.Unix()-86400 {
			used += q.Calls
		}
	}
	return used
}

func (l Ledger) Active() string {
	if len(l.Versions) == 0 {
		return ""
	}
	return l.Versions[0].Skill
}

// Only host-generated identifiers, catalog keys and counters can persist.
// The checksum detects torn or corrupt data, not a hostile local account.
type fileLedger struct {
	Schema  int
	Project string
	Ledger  Ledger
	Charges []Charge
}

func fileName(project string) string { return fmt.Sprintf("%x.ledger", sha256.Sum256([]byte(project))) }

func validRecord(r Record) bool {
	if !recordID.MatchString(r.ID) || r.At <= 0 || min(r.Files, r.Calls, r.Millis, r.Findings) < 0 {
		return false
	}
	if r.Skill != "" {
		if _, ok := Lookup(r.Skill); !ok {
			return false
		}
	}
	switch r.Kind {
	case "task", "review":
		if r.Baseline != "" || r.BaseFindings != 0 || r.Eligible {
			return false
		}
	case "trial":
		if r.Baseline != "" {
			if _, ok := Lookup(r.Baseline); !ok {
				return false
			}
		}
		if r.Baseline == r.Skill || r.BaseFindings < 0 || max(r.BaseFindings, r.Findings) > 8 || r.Eligible && (r.State != "done" || r.Findings == 0) {
			return false
		}
		if r.Skill == "" || r.Calls > 4 || r.Calls == 0 && (r.State == "done" || r.State == "running") {
			return false
		}
	default:
		return false
	}
	switch r.State {
	case "running", "done", "failed", "cancelled", "interrupted":
		return true
	case "kept", "reverted":
		return r.Kind != "trial"
	}
	return false
}

func validLedger(l Ledger) bool {
	if l.Revision == 0 || len(l.Records) > maxRecords || len(l.Versions) > maxVersions || len(l.Quota) > DailyLimit {
		return false
	}
	seen := map[string]Record{}
	for _, r := range l.Records {
		if !validRecord(r) || seen[r.ID].ID != "" {
			return false
		}
		seen[r.ID] = r
	}
	for i, v := range l.Versions {
		if v.Number < 1 || uint64(v.Number) > l.Revision || v.At <= 0 || v.Number != l.Versions[0].Number-i {
			return false
		}
		if v.Skill == "" {
			if v.Evidence != "" {
				return false
			}
		} else if r := seen[v.Evidence]; r.Kind != "trial" || r.State != "done" || !r.Eligible || r.Skill != v.Skill {
			return false
		}
	}
	total := 0
	for _, q := range l.Quota {
		if q.At <= 0 || q.Calls < 1 || q.Calls > 4 {
			return false
		}
		total += q.Calls
	}
	return total <= DailyLimit
}

// dir is the host's private archive root, never supplied by an agent.
func Load(dir *os.Root, project string) (Ledger, error) {
	if dir == nil || project == "" {
		return Ledger{}, ErrStore
	}
	storeMu.Lock()
	l, err := read(dir, fileName(project))
	storeMu.Unlock()
	if err == nil && expireTrials(&l, time.Now().Unix()) {
		// Re-read under the process lock before persisting recovery.
		return update(dir, project, func(*Ledger, int64) error { return unchanged })
	}
	return l, err
}

func expireTrials(l *Ledger, now int64) bool {
	changed := false
	for i, r := range l.Records {
		if r.Kind == "trial" && r.State == "running" && r.At <= now-int64(trialLease/time.Second) {
			l.Records[i].State = "interrupted"
			changed = true
		}
	}
	return changed
}

func readChecked(dir *os.Root, name string) ([]byte, error) {
	st, e := dir.Lstat(name)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil || !st.Mode().IsRegular() || st.Size() > maxLedgerSize {
		return nil, ErrStore
	}
	f, e := dir.Open(name)
	if e != nil {
		return nil, ErrStore
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return nil, ErrStore
	}
	b, e := io.ReadAll(io.LimitReader(f, maxLedgerSize+1))
	if e != nil || len(b) > maxLedgerSize {
		return nil, ErrStore
	}
	data, check, _ := bytes.Cut(b, []byte{'\n'})
	if !bytes.Equal(check, []byte(fmt.Sprintf("%x", sha256.Sum256(data)))) {
		return nil, ErrStore
	}
	return data, nil
}

func read(dir *os.Root, name string) (Ledger, error) {
	data, e := readChecked(dir, name)
	if e != nil || data == nil {
		return Ledger{}, e
	}
	var file fileLedger
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&file) != nil || dec.Decode(new(any)) != io.EOF || file.Schema != 1 || file.Project != name {
		return Ledger{}, ErrStore
	}
	file.Ledger.Quota = file.Charges
	if !validLedger(file.Ledger) {
		return Ledger{}, ErrStore
	}
	return file.Ledger, nil
}

func publish(dir *os.Root, name string, l Ledger) error {
	if !validLedger(l) {
		return ErrStale
	}
	data, e := json.Marshal(fileLedger{Schema: 1, Project: name, Ledger: l, Charges: l.Quota})
	if e != nil {
		return ErrStore
	}
	return publishChecked(dir, name, data)
}

func publishChecked(dir *os.Root, name string, data []byte) error {
	data = fmt.Appendf(data, "\n%x", sha256.Sum256(data))
	if len(data) > maxLedgerSize {
		return ErrStore
	}
	tmp := rand.Text() + ".part"
	f, e := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return ErrStore
	}
	defer dir.Remove(tmp)
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if closed := f.Close(); e != nil || closed != nil || dir.Rename(tmp, name) != nil {
		return ErrStore
	}
	if d, e := dir.Open("."); e == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// Lock a stable sibling inode, since the ledger itself is atomically replaced.
// A second host process fails closed instead of racing the budget check.
func guardJournal(dir *os.Root, name string) (*os.File, error) {
	guard := name + ".lock"
	if st, e := dir.Lstat(guard); !errors.Is(e, os.ErrNotExist) && (e != nil || !st.Mode().IsRegular()) {
		return nil, ErrStore
	}
	f, e := dir.OpenFile(guard, os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, ErrStore
	}

	st, e := f.Stat()
	path, pe := dir.Lstat(guard)
	if e != nil || pe != nil || !path.Mode().IsRegular() || !os.SameFile(st, path) {
		f.Close()
		return nil, ErrStore
	}
	if e = lockFile(f); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

// WithJournal serializes a project-specific engineering journal independently
// of the review ledger, with the same cross-process lock, checksum and atomic
// replace. A nil argument to edit means missing. Returning nil keeps the file.
// Do not call into the store recursively or perform network I/O from edit.
func WithJournal(dir *os.Root, project string, edit func([]byte) ([]byte, error)) error {
	if dir == nil || project == "" || edit == nil {
		return ErrStore
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	name := fmt.Sprintf("%x.journal", sha256.Sum256([]byte(project)))
	guard, e := guardJournal(dir, name)
	if e != nil {
		return e
	}
	defer guard.Close()
	data, e := readChecked(dir, name)
	if e != nil {
		return e
	}
	next, e := edit(data)
	if e != nil || next == nil {
		return e
	}
	if len(next) == 0 || bytes.ContainsRune(next, '\n') {
		return ErrStore
	}
	return publishChecked(dir, name, next)
}

func update(dir *os.Root, project string, fn func(*Ledger, int64) error) (Ledger, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	if dir == nil || project == "" {
		return Ledger{}, ErrStore
	}
	name := fileName(project)
	guard, e := guardJournal(dir, name)
	if e != nil {
		return Ledger{}, e
	}
	defer guard.Close()
	l, e := read(dir, name)
	if e != nil {
		return Ledger{}, e
	}
	now := time.Now().Unix()
	recovered := expireTrials(&l, now)
	e = fn(&l, now)
	if e == unchanged && !recovered {
		return l, nil
	}
	if e != nil && e != unchanged {
		return Ledger{}, e
	}
	l.Quota = slices.DeleteFunc(l.Quota, func(q Charge) bool { return q.At <= now-86400 })
	l.Revision++
	if e = publish(dir, name, l); e != nil {
		return Ledger{}, e
	}
	return l, nil
}

var unchanged = errors.New("duplicate record")

func push(l *Ledger, r Record) error {
	if len(l.Records) == maxRecords {
		// Retain pending runs and the evidence behind every restorable version.
		i := -1
		for n := len(l.Records) - 1; n >= 0; n-- {
			old := l.Records[n]
			if old.State != "running" && !slices.ContainsFunc(l.Versions, func(v Version) bool { return v.Evidence == old.ID }) {
				i = n
				break
			}
		}
		if i < 0 {
			return ErrStale
		}
		l.Records = slices.Delete(l.Records, i, i+1)
	}
	l.Records = slices.Insert(l.Records, 0, r)
	return nil
}

// Reserve is the sole admission path for trials. The durable debit and the
// running record share a single commit before the first model request.
func Reserve(dir *os.Root, project string, rev uint64, r Record) (Ledger, error) {
	return update(dir, project, func(l *Ledger, now int64) error {
		r.At = now
		if l.Revision != rev || r.Kind != "trial" || r.State != "running" || !validRecord(r) {
			return ErrStale
		}
		if slices.ContainsFunc(l.Records, func(v Record) bool { return v.ID == r.ID || v.Kind == "trial" && v.State == "running" }) {
			return ErrStale
		}
		if l.Used(time.Unix(now, 0))+r.Calls > DailyLimit {
			return ErrBudget
		}
		l.Quota = append(l.Quota, Charge{At: now, Calls: r.Calls})
		return push(l, r)
	})
}

// Append updates one host-issued run in place. A terminal callback cannot
// create trial credit, overwrite a later verdict or revive an old attempt.
func Append(dir *os.Root, project string, r Record) (Ledger, error) {
	return update(dir, project, func(l *Ledger, now int64) error {
		i := slices.IndexFunc(l.Records, func(v Record) bool { return v.ID == r.ID })
		if i < 0 {
			if r.Kind == "trial" {
				return ErrStale
			}
			if r.At == 0 {
				r.At = now
			}
			return push(l, r)
		}
		old := l.Records[i]
		r.At = old.At
		if r == old {
			return unchanged
		}
		if r.Kind != old.Kind || r.Skill != old.Skill || r.State == "running" {
			return ErrStale
		}
		if old.Kind == "trial" && (r.Baseline != old.Baseline || r.Calls > old.Calls || r.State == "done" && r.Calls != old.Calls) {
			return ErrStale
		}
		if old.State != "running" && !(old.State == "done" && (r.State == "kept" || r.State == "reverted")) {
			return ErrStale
		}
		l.Records = slices.Delete(l.Records, i, i+1)
		return push(l, r)
	})
}

// Change appends a version even when restoring an older method. Adoption
// consumes only a completed host trial, never a client-provided prompt.
func Change(dir *os.Root, project string, rev uint64, action Action, evidenceID string) (Ledger, error) {
	return update(dir, project, func(l *Ledger, now int64) error {
		if rev != l.Revision {
			return ErrStale
		}
		next := Version{Number: 1, At: now}
		if len(l.Versions) > 0 {
			next.Number = l.Versions[0].Number + 1
		}
		switch action.Kind {
		case "adopt":
			if !slices.ContainsFunc(l.Records, func(v Record) bool {
				return v.Kind == "trial" && v.State == "done" && v.Eligible && v.Baseline == l.Active() && v.ID == evidenceID && v.Skill == action.Skill
			}) {
				return ErrStale
			}
			next.Skill, next.Evidence = action.Skill, evidenceID
		case "rollback":
			i := slices.IndexFunc(l.Versions, func(v Version) bool { return v.Number == action.Version })
			if i < 0 || l.Versions[i].Skill == "" {
				return ErrStale
			}
			next.Skill, next.Evidence = l.Versions[i].Skill, l.Versions[i].Evidence
		case "disable":
		case "clear":
			if slices.ContainsFunc(l.Records, func(r Record) bool { return r.State == "running" }) {
				return ErrStale
			}
			l.Records, l.Versions = nil, nil
			return nil
		default:
			return ErrStale
		}
		if l.Active() == next.Skill {
			return ErrStale
		}
		l.Versions = slices.Insert(l.Versions, 0, next)
		if len(l.Versions) > maxVersions {
			l.Versions = l.Versions[:maxVersions]
		}
		return nil
	})
}

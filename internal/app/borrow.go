package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/link"
	"woody/internal/provider"
	"woody/internal/runner"
	"woody/internal/team"
)

const maxCalls = 7
const maxNotes = 3

type borrowCall struct {
	ID, Digest string
	Notes      int
}
type borrowState struct {
	Until         time.Time
	Epoch, Cursor string
	Calls         []borrowCall
	Notes         []string
	Delivered     int
	Frozen        bool
}

func (m *Model) borrowJob(j *team.Job, policy, repo string) error {
	if j.Scope == "." || len(j.Scope) > 512 || !sourcePath(j.Scope) || len(j.Goal) > 8500 || scrub(j.Goal) != j.Goal {
		return outsideCode
	}
	for _, n := range m.sharing.pool.machines() {
		if a := n.Loan; !n.Incoming && n.Online && a != nil && policy == link.Borrow+n.Node+"/"+a.ID {
			j.Worker = &poolJob{policy: policy, repo: repo}
			j.Name = a.Name + " @ " + n.Name + " → " + m.currentProjectName()
			j.Backups = nil
			return nil
		}
	}
	return changed
}

func (m *Model) steer(cursor, text string) error {
	p := m.sharing.pool
	text = strings.TrimSpace(text)
	if cursor == "" || p == nil || p.queue == nil || p.queue.State != "running" || text == "" || len(text) > 1000 || scrub(text) != text || strings.ContainsRune(text, 0) {
		return changed
	}
	l := p.queue
	for _, j := range l.Jobs {
		r := j.Remote
		if r == nil || r.Cursor != cursor || r.Frozen || len(r.Calls) >= maxCalls || len(r.Notes) >= maxNotes || j.State != "running" || !l.live(j) {
			continue
		}
		r.Notes = append(r.Notes, text)
		r.Cursor = rand.Text()
		if e := l.persist(); e != nil {
			r.Cursor = cursor
			r.Notes = r.Notes[:len(r.Notes)-1]
			return e
		}
		return nil
	}
	return changed
}

// Caller holds the project mutex. Re-linking the same host cannot revive a pending job.
func (l *journal) live(j checkpoint) bool {
	t := l.p.Links[j.Dispatch.Node]
	return l.p.queue == l && !l.p.closing && l.m.sharing.pool == l.p && t.Endpoint != "" && t.Epoch == j.Remote.Epoch && t.Until.Equal(j.Remote.Until) && time.Now().Before(t.Until) && time.Now().Before(l.Until)
}

type loanExchange struct {
	Tool, Path, Query, Result string
	Line                      int
}
type loanProposal struct {
	Tool, Path, Query, Note string
	Line                    int
	Edits                   []provider.Edit
}
type loanInput struct {
	Goal, Scope string
	History     []loanExchange
	Constraints []string `json:",omitempty"`
	TurnsLeft   int
}

func parseProposal(text string) (loanProposal, error) {
	var v loanProposal
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if len(text) > 24000 || scrub(text) != text || d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		return loanProposal{}, outsideCode
	}
	switch v.Tool {
	case "apply_patch":
		if len(v.Edits) == 0 || len(v.Edits) > 12 || v.Path != "" || v.Query != "" || v.Line != 0 {
			return loanProposal{}, outsideCode
		}
	case "read_file", "search_code":
		if len(v.Edits) > 0 || v.Tool == "read_file" && (v.Query != "" || v.Line < 1) || v.Tool == "search_code" && (v.Path != "" || v.Line != 0 || v.Query == "") {
			return loanProposal{}, outsideCode
		}
	case "stop":
		return loanProposal{}, fmt.Errorf("远端成员 · %s", limited(v.Note, 300))
	default:
		return loanProposal{}, outsideCode
	}
	return v, nil
}

func (w *poolJob) borrow(parent context.Context, q agent.Request) (agent.Result, error) {
	var none agent.Result
	l := w.log
	m, p := l.m, l.p
	node, grant, _ := strings.Cut(strings.TrimPrefix(w.policy, link.Borrow), "/")
	m.mu.Lock()
	// Several independent modules can target the same member. Serialize
	// these calls without falling back to a different account or host.
	for p.reserved[node] != "" {
		t := p.Links[node]
		if p.closing || p.queue != l || time.Now().After(t.Until) || time.Now().After(l.Until) {
			m.mu.Unlock()
			return none, changed
		}
		m.mu.Unlock()
		if !sleepPool(parent, 500*time.Millisecond) {
			return none, parent.Err()
		}
		m.mu.Lock()
	}
	j := &l.Jobs[w.index]
	r := j.Remote
	t := p.Links[node]
	if r == nil || !q.Disposable || q.Revision || !slices.Equal(q.Allowed, []string{j.Scope}) || j.Goal != q.Description || !slices.Contains(l.Targets, node) {
		m.mu.Unlock()
		return none, changed
	}
	if j.Dispatch.ID == "" {
		j.Dispatch = link.Dispatch{ID: rand.Text(), Node: node, Member: grant, Mode: "loan"}
		r.Cursor = rand.Text()
	}
	d := j.Dispatch
	if !l.live(*j) || d.Node != node || d.Member != grant {
		m.mu.Unlock()
		return none, changed
	}
	j.State = "running"
	err := l.persist()
	if err != nil {
		m.mu.Unlock()
		return none, err
	}
	p.reserved[node] = d.ID
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(p.reserved, node); m.mu.Unlock() }()
	ctx, cancel := context.WithDeadline(parent, minDeadline(t.Until, l.Until))
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	head, e := team.Head(ctx, q.Repo)
	if e != nil || head != l.Base {
		return none, changed
	}
	scope, e := newCodeGrant(q.Repo, j.Scope)
	if e != nil || scope == "." {
		return none, outsideCode
	}
	base, e := baseline.CaptureBaseline(q.Repo)
	if e != nil {
		return none, e
	}
	q.BaselineID = base.ID
	q.Allowed = nil
	q.Scopes = []string{scope}
	view, e := openCode(ctx, q)
	if e != nil {
		return none, e
	}
	var names []string
	for _, name := range view.paths {
		if _, ok := view.source(name); ok {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return none, outsideCode
	}
	in := loanInput{Goal: j.Goal, Scope: scope, History: []loanExchange{{Tool: "list_directory", Result: limited(strings.Join(names, "\n"), 2000)}}}
	spent := 0
	for i := 0; i < maxCalls; i++ {
		m.mu.Lock()
		count := len(r.Notes)
		fresh := i == len(r.Calls)
		if !fresh {
			count = r.Calls[i].Notes
		}
		in.Constraints = slices.Clone(r.Notes[:count])
		in.TurnsLeft = maxCalls - i
		data, _ := json.Marshal(in)
		spent += len(data)
		call := borrowCall{ID: rand.Text(), Digest: loanDigest(string(data)), Notes: count}
		if spent > 112000 || len(data) > 32000 || scrub(string(data)) != string(data) || !l.live(*j) {
			m.mu.Unlock()
			return none, outsideCode
		}
		if fresh {
			r.Calls = append(r.Calls, call)
			err = l.persist()
		} else {
			if call.Digest != r.Calls[i].Digest {
				err = changed
			}
			call = r.Calls[i]
		}
		m.mu.Unlock()
		if err != nil {
			return none, err
		}

		reply, e := w.callMember(ctx, t, grant, call, string(data), fresh)
		if e != nil {
			return none, e
		}
		m.mu.Lock()
		r.Delivered = max(r.Delivered, count)
		superseded := len(r.Notes) > count
		valid := l.live(*j)
		if valid {
			err = l.persist()
		}
		m.mu.Unlock()
		if !valid || err != nil {
			return none, changed
		}
		answer, e := parseProposal(reply)
		if superseded && (e != nil || answer.Tool == "apply_patch") {
			continue
		}
		if e != nil {
			return none, e
		}
		if answer.Tool != "apply_patch" {
			out, e := view.query(ctx, provider.Action{Name: answer.Tool, Path: answer.Path, Line: answer.Line, Query: answer.Query})
			if e != nil || scrub(out) != out {
				return none, outsideCode
			}
			in.History = append(in.History, loanExchange{answer.Tool, answer.Path, answer.Query, out, answer.Line})
			continue
		}
		m.mu.Lock()
		if len(r.Notes) != count {
			m.mu.Unlock()
			continue
		}
		r.Frozen = true
		err = l.persist()
		m.mu.Unlock()
		if err != nil {
			return none, err
		}
		edits, e := view.edits(ctx, nil, answer.Edits)
		if e != nil || len(edits) == 0 {
			return none, outsideCode
		}
		if e = team.Publish(ctx, q, view.base, edits); e != nil {
			return none, e
		}
		cmd := exec.CommandContext(ctx, "git", "diff", "--text", "--no-ext-diff", "--no-textconv", "--no-color", "--")
		cmd.Dir = q.Repo
		diff, e := cmd.Output()
		if e != nil || len(diff) == 0 || len(diff) > 30<<10 || scrub(string(diff)) != string(diff) {
			return none, outsideCode
		}
		if !m.askPermission(ctx, runner.Permission{Task: q.TaskID, Repo: q.Repo, Kind: "diff", Title: j.Name + " · " + scope, Input: string(diff)}) {
			return none, changed
		}
		w.execution = team.Execution{ID: d.ID, Host: t.Node, Member: j.Name, Base: l.Base}
		return agent.Result{AgentOutput: limited(answer.Note, 500)}, nil
	}
	return none, errors.New("远端成员已达到本次调用上限")
}

// Commit the round identity before sending any source. On an ambiguous
// response or process restart, only read the receipt, never replay inference.
func (w *poolJob) callMember(ctx context.Context, t trust, grant string, c borrowCall, input string, fresh bool) (string, error) {
	l := w.log
	ctx, done := context.WithTimeout(ctx, 5*time.Minute)
	defer done()
	q := link.Query{Op: "receipt", ID: c.ID, Base: grant, Repo: c.Digest}
	delay := 250 * time.Millisecond
	for ctx.Err() == nil {
		l.m.mu.Lock()
		j := &l.Jobs[w.index]
		valid := l.live(*j)
		snapshot := *j
		l.m.mu.Unlock()
		if !valid {
			return "", changed
		}
		req := q
		if fresh {
			// Probe is side-effect free. Retry it before sending any content.
			if e := l.checkLoan(ctx, snapshot); e != nil {
				if !errors.Is(e, link.ErrNetwork) {
					return "", e
				}
				l.m.mu.Lock()
				j.State = "offline"
				l.m.mu.Unlock()
				if !sleepPool(ctx, delay) {
					break
				}
				delay = min(3*time.Second, delay*2)
				continue
			}
			req.Op = "borrow"
			req.Job = &link.Dispatch{Context: input}
		}
		reply, e := link.Direct(ctx, t.Endpoint, t.Node, l.p.Key, req)
		if e != nil && !errors.Is(e, link.ErrNetwork) {
			return "", e
		}
		if e == nil && reply.State == "ready" {
			l.m.mu.Lock()
			j.State = "running"
			l.m.mu.Unlock()
			return reply.Text, nil
		}
		if e == nil && reply.State != "running" && reply.State != "busy" {
			return "", errInterrupted
		}
		fresh = fresh && e == nil && reply.State == "busy"
		l.m.mu.Lock()
		j.State = "running"
		if e != nil {
			j.State = "offline"
		}
		l.m.mu.Unlock()
		if !sleepPool(ctx, delay) {
			break
		}
		delay = min(3*time.Second, delay*2)
	}
	if l.p.ctx.Err() == nil {
		cancelCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_, _ = link.Direct(cancelCtx, t.Endpoint, t.Node, l.p.Key, link.Query{Op: "cancel", ID: c.ID})
	}
	return "", ctx.Err()
}

// Both the project and lending host must still authorize a remote change
// before running the project tests and again before touching the checkout.
func (l *journal) CheckLoans(ctx context.Context) error {
	l.m.mu.Lock()
	var jobs []checkpoint
	for _, j := range l.Jobs {
		if j.Remote != nil {
			jobs = append(jobs, j)
		}
	}
	l.m.mu.Unlock()
	for _, j := range jobs {
		if err := l.checkLoan(ctx, j); err != nil {
			return err
		}
	}
	return nil
}
func (l *journal) checkLoan(ctx context.Context, j checkpoint) error {
	l.m.mu.Lock()
	if !l.live(j) {
		l.m.mu.Unlock()
		return changed
	}
	t := l.p.Links[j.Dispatch.Node]
	l.m.mu.Unlock()
	info, e := link.Direct(ctx, t.Endpoint, t.Node, l.p.Key, link.Query{Op: "probe", ID: "loan-v1"})
	if e != nil {
		return e
	}
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	if !l.live(j) || info.Info == nil || info.Info.Node != t.Node || info.Info.Loan == nil || info.Info.Loan.ID != j.Dispatch.Member {
		return changed
	}
	return nil
}

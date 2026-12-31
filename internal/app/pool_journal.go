package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/deps"
	"woody/internal/fleet"
	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/team"
)

type checkpoint struct {
	Remote                                                               *borrowState `json:",omitempty"`
	Role                                                                 deps.Role    `json:",omitempty"`
	Sent, Size                                                           int          `json:"-"`
	Member, Name, Goal, Scope, Policy, State, Route, Note, Repo, Binding string
	After                                                                []int
	Dispatch                                                             link.Dispatch
	Artifact                                                             link.Artifact
	Contribution                                                         team.Contribution
}
type graph struct {
	Base, Baseline, Description, State, Task, Project, Account, Owner string
	Issue                                                             int
	Until                                                             time.Time
	Verify                                                            agent.Verification
	Jobs                                                              []checkpoint
	Targets                                                           []string
}
type sealedGraph struct {
	Graph     graph
	Signature []byte
}

func (g graph) message() []byte {
	data, _ := json.Marshal(g)
	return append([]byte("woody/queue/v1\x00"), data...)
}

type journal struct {
	graph
	m        *Model
	p        *pool
	resuming bool
}

func (m *Model) bindingID(id string) string {
	cfg, cli := m.binding(id)
	b, _ := json.Marshal([]any{cfg, cli})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (m *Model) poolJob(j *team.Job, policy, repo string) error {
	p := m.sharing.pool
	if p == nil || len(policy) > 256 {
		return changed
	}
	if strings.HasPrefix(policy, link.Borrow) {
		return m.borrowJob(j, policy, repo)
	}
	valid := false
	for _, v := range p.machines() {
		if !v.Incoming && (policy == link.Auto || v.Node == policy || strings.HasPrefix(policy, v.Node+"/")) {
			valid = true
		}
	}
	if !valid {
		return changed
	}
	j.Worker = &poolJob{policy: policy, repo: repo}
	j.Name = "自动分配 · " + j.Name
	if policy != link.Auto {
		k, id, _ := strings.Cut(policy, "/")
		j.Name = p.Links[k].Name + " · " + id
	}
	j.Backups = nil
	return nil
}
func (m *Model) journalBatch(b *team.Batch, issue int, account string) {
	if b == nil || b.Journal != nil || m.sharing.pool == nil {
		return
	}
	p := m.sharing.pool
	l := &journal{m: m, p: p}
	l.State = "queued"
	l.Issue = issue
	l.Account = account
	l.Project = m.repoPath
	l.Owner = m.sharing.node
	for _, v := range p.machines() {
		if !v.Incoming {
			l.Targets = append(l.Targets, v.Node)
		}
	}
	found := false
	for i, j := range b.Jobs {
		c := checkpoint{Role: j.Role, Member: j.Member, Goal: j.Goal, Name: j.Name, Scope: j.Scope, After: j.After, State: "waiting", Binding: m.bindingID(j.Member)}
		if w, ok := j.Worker.(*poolJob); ok {
			found = true
			w.log = l
			w.index = i
			c.Policy = w.policy
			if strings.HasPrefix(w.policy, link.Borrow) {
				node, _, _ := strings.Cut(strings.TrimPrefix(w.policy, link.Borrow), "/")
				c.Remote = &borrowState{Epoch: p.Links[node].Epoch, Until: p.Links[node].Until}
			}
			c.Repo = w.repo
		}
		// An interactive dispatch always requires its original device.
		if _, ok := j.Worker.(*remoteJob); ok || len(j.Backups) > 0 {
			c.Binding = ""
		}
		l.Jobs = append(l.Jobs, c)
	}
	if found {
		b.Journal = l
	}
}
func (l *journal) persist() error {
	if l.p.closing || l.p.queue != l {
		return changed
	}
	if l.p.store.Save("queue", sealedGraph{l.graph, ed25519.Sign(l.p.Key, l.graph.message())}) != nil {
		l.p.warning = fleet.ErrStore.Error()
		return fleet.ErrStore
	}
	return nil
}
func (l *journal) Begin(q agent.Request, head string) error {
	m := l.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sharing.pool != l.p || l.p.closing || m.repoPath != l.Project {
		return changed
	}
	if l.resuming {
		if head != l.Base || q.BaselineID != l.Baseline || q.Verification != l.Verify || q.Description != l.Description || time.Now().After(l.Until) {
			l.p.warning = errInterrupted.Error()
			return changed
		}
	} else {
		if scrub(q.Description) != q.Description {
			return changed
		}
		l.Base = head
		l.Baseline = q.BaselineID
		l.Verify = q.Verification
		l.Description = q.Description
		l.Until = time.Now().Add(link.TaskWindow)
	}
	l.p.warning = ""
	l.Task = q.TaskID
	l.p.queue = l
	l.State = "running"
	return l.persist()
}
func (l *journal) Start(i int) (*team.Checkpoint, error) {
	l.m.mu.Lock()
	c := l.Jobs[i]
	if c.Remote != nil && c.Dispatch.ID != "" && !l.live(c) {
		l.m.mu.Unlock()
		return nil, changed
	}
	if c.State == "ready" {
		l.m.mu.Unlock()
		b, e := l.p.store.Get(c.Artifact)
		if e != nil {
			return nil, e
		}
		return &team.Checkpoint{Contribution: c.Contribution, Route: c.Route, Note: c.Note, Patch: b}, nil
	}
	defer l.m.mu.Unlock()
	if c.State != "waiting" && c.Policy == "" {
		return nil, errInterrupted
	}
	l.Jobs[i].State = "queued"
	if c.Policy == "" {
		l.Jobs[i].State = "running"
	}
	return nil, l.persist()
}
func (l *journal) Save(i int, c team.Checkpoint) error {
	a, e := l.p.store.Put(c.Patch, strings.Join(c.Files, "\n"))
	if e != nil {
		return e
	}
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	r := &l.Jobs[i]
	if r.Remote != nil && !l.live(*r) {
		return changed
	}
	r.State = "ready"
	r.Artifact = a
	r.Note = c.Note
	r.Route = c.Route
	r.Contribution = c.Contribution
	return l.persist()
}
func (l *journal) Seal() error {
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	l.State = "verifying"
	return l.persist()
}
func (l *journal) Finish(ok bool) {
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	if l.p.closing {
		return
	}
	l.State = "failed"
	if ok {
		l.State = "reviewing"
	}
	for i, c := range l.Jobs {
		if c.State != "ready" {
			l.Jobs[i].State = "failed"
		}
	}
	_ = l.persist()
}
func (l *journal) activities() []link.Activity {
	var out []link.Activity
	for _, j := range l.Jobs {
		d := j.Dispatch
		state := j.State
		if l.State == "verifying" || l.State == "reviewing" && l.m.sessionState() == "reviewing" {
			state = l.State
		}
		name := l.p.Links[d.Node].Name
		if name == "" {
			name = j.Name
		}
		if r := j.Remote; r != nil {
			a := link.Activity{ID: d.ID, Name: j.Name, Scope: j.Scope, State: state, Round: len(r.Calls), Delivered: r.Delivered, Pending: len(r.Notes) - r.Delivered}
			if state == "running" && !r.Frozen && len(r.Notes) < maxNotes && len(r.Calls) < maxCalls && l.State == "running" {
				a.Steering = r.Cursor
			}
			out = append(out, a)
			continue
		}
		out = append(out, link.Activity{ID: d.ID, Name: name, State: state, Member: d.Member, Scope: j.Scope, Sent: j.Sent, Size: max(j.Size, j.Artifact.Size)})
	}
	return out
}

// Reopen only an approved, pre-verification graph. A local process in flight
// cannot be reconciled by ID, unlike a remote job. Never launch it twice.
func (m *Model) recoverQueue(p *pool) {
	l := &journal{m: m, p: p, resuming: true}
	var saved sealedGraph
	if e := p.store.Load("queue", &saved); e != nil {
		if !os.IsNotExist(e) {
			p.warning = errInterrupted.Error()
		}
		return
	}
	l.graph = saved.Graph
	if l.Owner != m.sharing.node || !ed25519.Verify(p.Key.Public().(ed25519.PublicKey), l.graph.message(), saved.Signature) {
		p.warning = errInterrupted.Error()
		return
	}
	p.queue = l
	if l.State != "running" {
		if l.State == "verifying" {
			p.warning = errInterrupted.Error()
		}
		return
	}
	p.warning = errInterrupted.Error()
	if m.repoPath != l.Project || time.Now().After(l.Until) || !m.canSwitchRepo() {
		return
	}
	b := &team.Batch{Relay: true, Journal: l}
	for i, c := range l.Jobs {
		j := team.Job{Role: c.Role, Member: c.Member, Name: c.Name, Goal: c.Goal, Scope: c.Scope, After: c.After}
		if c.Policy != "" {
			j.Worker = &poolJob{index: i, log: l, policy: c.Policy, repo: c.Repo}
		} else if c.Role == deps.Plan || c.Role == deps.Review {
			if (c.State != "waiting" && c.State != "ready") || c.Binding == "" || c.Binding != m.bindingID(c.Member) {
				return
			}
			reader, e := m.relayReader(c.Member, c.Role == deps.Review)
			if e != nil {
				return
			}
			j.Worker = reader.Worker
		} else {
			if c.Binding == "" || c.State != "ready" && (c.State != "waiting" || c.Binding != m.bindingID(c.Member) || !slices.Contains(m.writers(), c.Member)) {
				return
			}
			j.Worker, _ = m.workerFor(c.Member)
		}
		b.Jobs = append(b.Jobs, j)
	}
	if b.Validate() != nil {
		return
	}
	if l.Issue != 0 {
		go m.resumeIssue(p, l, b, filepath.Dir(m.appearancePath))
		return
	}
	if m.verify != l.Verify || !m.startTask(b, l.Description, "", nil, true) {
		return
	}
}
func (m *Model) resumeIssue(p *pool, l *journal, b *team.Batch, home string) {
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	c, e := forge.Connect(ctx, l.Project)
	if e != nil || c.Login != l.Account {
		return
	}
	d, e := c.Delivery(home, l.Issue)
	if e != nil || d.Task != l.Task || d.Phase != forge.Failed || d.Head != l.Base || len(d.Jobs) != len(b.Jobs) {
		return
	}
	i, e := c.Issue(ctx, l.Issue)
	if e != nil || !d.Unchanged(i) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sharing.pool != p || p.queue != l || !m.canSwitchRepo() || m.github != nil {
		return
	}
	if l.Verify != m.verify && !(l.Verify.Directory == m.verify.Directory && (l.Verify.Command == "go test ." || l.Verify.Command == "go test ./...")) {
		return
	}
	panel := &pullPanel{open: true, path: l.Project, client: c}
	panel.track = d
	panel.ticket = i
	panel.plan = b
	panel.verify = l.Verify
	panel.issues = true
	m.github = panel
	m.runIssue(panel)
}

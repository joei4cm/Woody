package app

import (
	"context"
	"crypto/ed25519"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/team"
)

type received struct {
	From   string
	Job    link.Dispatch
	Result link.PeerResult
	Until  time.Time
}

func (m *Model) servePeer(ctx context.Context, p *pool, from string, q link.Query) (link.Reply, error) {
	m.mu.Lock()
	t := p.Links[from]
	if m.sharing.pool != p || p.closing || t.Endpoint != "" || !time.Now().Before(t.Until) || p.inbox == nil {
		m.mu.Unlock()
		return link.Reply{}, changed
	}
	if q.Op == "unlink" {
		err := m.unlink(p, from)
		m.mu.Unlock()
		return link.Reply{}, err
	}
	repo := m.repoPath
	if q.Op == "probe" {
		info := link.Machine{Node: m.sharing.node, Project: limited(scrub(m.currentProjectName()), 100), Platform: runtime.GOOS + "/" + runtime.GOARCH, Ready: m.canSwitchRepo(), Online: true, Until: t.Until}
		for _, id := range m.writers() {
			if len(info.Writers) >= 32 {
				break
			}
			if len(id) <= 180 && scrub(id) == id {
				info.Writers = append(info.Writers, link.Preset{ID: id, Name: limited(scrub(m.relayName(id)), 100)})
			}
		}
		if q.ID == "loan-v1" {
			info.Loan = m.loan(t)
		}
		m.mu.Unlock()
		info.Compatible = q.Base == "" || team.HasBase(ctx, repo, q.Base) && (q.Repo == "git" || forge.SameRepository(ctx, repo, q.Repo))
		return link.Reply{Info: &info}, nil
	}
	defer m.mu.Unlock()
	if !peerKey.MatchString(q.ID) {
		return link.Reply{}, changed
	}
	// Bound tombstones even on indefinitely linked hosts.
	now := time.Now()
	for id, item := range p.inbox {
		if id != q.ID && p.active[id] == nil && now.After(item.Until) {
			delete(p.inbox, id)
		}
	}
	r := p.inbox[q.ID]
	if r != nil && r.From != from {
		return link.Reply{}, changed
	}
	if q.Op == "cancel" {
		if r == nil {
			if len(p.inbox) >= 128 {
				return link.Reply{}, changed
			}
			r = &received{From: from, Job: link.Dispatch{ID: q.ID}, Until: minDeadline(t.Until, now.Add(link.TaskWindow))}
			p.inbox[q.ID] = r
		}
		if stop := p.active[q.ID]; stop != nil {
			stop()
		}
		r.Result = link.PeerResult{ID: q.ID, State: "closed"}
		return link.Reply{State: "closed"}, p.store.Save("inbox", p.inbox)
	}
	if r != nil && time.Now().After(r.Until) {
		return link.Reply{State: "closed"}, nil
	}
	if q.Op == "borrow" || q.Op == "receipt" {
		return m.serveLoan(p, t, q, r)
	}
	if r != nil && r.Job.Mode == "loan" {
		return link.Reply{}, changed
	}
	if q.Op == "claim" {
		if q.Job == nil || q.Job.ID != q.ID {
			return link.Reply{}, changed
		}
		j := *q.Job
		if r != nil {
			if j != r.Job {
				return link.Reply{}, changed
			}
			res := r.Result
			return link.Reply{State: res.State, Result: &res}, nil
		}
		if len(p.inbox) >= 128 || j.Node != m.sharing.node || j.Mode != "" || j.Scope == "" || !filepath.IsLocal(j.Scope) || filepath.ToSlash(filepath.Clean(j.Scope)) != j.Scope || len(j.Scope) > 512 || sensitivePath(j.Scope) || len(j.Base) != 40 || len(j.Repo) > 256 || strings.TrimSpace(j.Goal) == "" || len(j.Goal) > 8500 || len(j.Context) > 24000 || len(j.Input.Files) > 4096 || j.Input.Size < 0 || j.Input.Size > team.PeerLimit || strings.ContainsRune(j.Context+j.Goal+j.Scope, 0) || scrub(j.Goal+j.Context+j.Scope) != j.Goal+j.Context+j.Scope || !slices.Contains(m.writers(), j.Member) {
			return link.Reply{}, changed
		}
		if !m.canSwitchRepo() {
			return link.Reply{State: "busy"}, nil
		}
		r = &received{From: from, Job: j, Result: link.PeerResult{ID: j.ID, State: "queued"}, Until: minDeadline(t.Until, time.Now().Add(link.TaskWindow))}
		p.inbox[q.ID] = r
		if p.store.Save("inbox", p.inbox) != nil {
			delete(p.inbox, q.ID)
			return link.Reply{}, changed
		}
	}
	if r == nil {
		return link.Reply{State: "missing"}, nil
	}
	if q.Op == "put" || q.Op == "get" {
		if q.Block == nil {
			return link.Reply{}, changed
		}
		b := *q.Block
		var e error
		switch {
		case q.Op == "put" && r.Result.State == "queued":
			b.Offset, e = p.store.Append(from+q.ID, r.Job.Input, b.Offset, b.Data)
			b.Data = nil
		case q.Op == "get" && r.Result.State == "ready":
			b.Data, e = p.store.Read(r.Result.Output, b.Offset)
		default:
			return link.Reply{}, changed
		}
		return link.Reply{Block: &b}, e
	}
	if q.Op == "start" && r.Result.State == "queued" {
		if !m.canSwitchRepo() {
			return link.Reply{State: "busy"}, nil
		}
		j := r.Job
		if !slices.Contains(m.writers(), j.Member) {
			return link.Reply{}, changed
		}
		worker, _ := m.workerFor(j.Member)
		if worker == nil {
			return link.Reply{}, changed
		}
		r.Result.State = "running"
		if p.store.Save("inbox", p.inbox) != nil {
			r.Result.State = "queued"
			return link.Reply{}, changed
		}
		run, stop := context.WithDeadline(p.ctx, r.Until)
		p.active[j.ID] = stop
		go func() {
			defer stop()
			data, err := p.store.Get(j.Input)
			var out team.Parcel
			if err == nil && j.Repo != "git" && !forge.SameRepository(run, repo, j.Repo) {
				err = changed
			}
			if err == nil {
				out, err = team.RunPeer(run, repo, j.Base, j.ID, j.Scope, j.Goal, team.Parcel{Patch: data, Files: j.Input.Files, Note: j.Context}, worker, sensitivePath)
			}
			res := link.PeerResult{ID: j.ID, State: "ready", Note: out.Note}
			if err == nil {
				res.Output, err = p.store.Put(out.Patch, out.Files)
			}
			if err != nil || run.Err() != nil {
				res = link.PeerResult{ID: j.ID, State: "failed"}
			} else {
				res.Signature = ed25519.Sign(p.Key, receipt(j, res))
			}
			m.mu.Lock()
			delete(p.active, j.ID)
			if !p.closing && r.Result.State == "running" {
				r.Result = res
				if p.store.Save("inbox", p.inbox) != nil {
					r.Result.State = "interrupted"
				}
				m.publishAlert(link.Alert{State: r.Result.State, Task: j.ID, Peer: true}, nil)
			}
			m.mu.Unlock()
			m.poke()
		}()
		m.poke()
	}
	res := r.Result
	return link.Reply{State: res.State, Result: &res}, nil
}

// Only a local operator or a fresh full grant can release an interrupted
// execution. A coordinator signature cannot authorize a second CLI launch.
func (p *pool) retry(id string) error {
	r := p.inbox[id]
	if r == nil || r.Job.Mode == "loan" || r.Result.State != "interrupted" || time.Now().After(r.Until) || time.Now().After(p.Links[r.From].Until) {
		return changed
	}
	r.Result.State = "queued"
	if p.store.Save("inbox", p.inbox) != nil {
		r.Result.State = "interrupted"
		return changed
	}
	return nil
}

package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/link"
	"woody/internal/team"
)

type poolJob struct {
	log          *journal
	index        int
	policy, repo string
	execution    team.Execution
}

func (w *poolJob) Execution() team.Execution { return w.execution }
func (w *poolJob) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"核对基准与主机能力"}, nil
}

type placement struct {
	t      trust
	writer string
	score  int
}

func (w *poolJob) pick(ctx context.Context, d link.Dispatch) (trust, string, error) {
	l := w.log
	p := l.p
	m := l.m
	m.mu.Lock()
	var peers []trust
	chosen, id, _ := strings.Cut(w.policy, "/")
	for _, k := range l.Targets {
		t := p.Links[k]
		if t.Endpoint != "" && time.Now().Before(t.Until) && (chosen == link.Auto || chosen == k) {
			peers = append(peers, t)
		}
	}
	preferred := l.Jobs[w.index].Member
	m.mu.Unlock()
	if len(peers) == 0 {
		return trust{}, "", changed
	}
	// Probe in parallel. A dead machine should not hold up another idle one.
	probe, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	ch := make(chan placement, len(peers))
	for _, t := range peers {
		go func() {
			v, e := link.Direct(probe, t.Endpoint, t.Node, p.Key, link.Query{Op: "probe", Base: d.Base, Repo: d.Repo})
			o := placement{}
			if e == nil && v.Info != nil && v.Info.Node == t.Node && v.Info.Ready && v.Info.Compatible {
				for _, a := range v.Info.Writers {
					if a.ID == "" || len(a.ID) > 180 || id != "" && id != a.ID {
						continue
					}
					if o.writer == "" {
						o = placement{t, a.ID, 1}
					}
					if a.ID == preferred {
						o = placement{t, a.ID, 0}
						break
					}
				}
			}
			ch <- o
		}()
	}
	var options []placement
	for range peers {
		if x := <-ch; x.writer != "" {
			options = append(options, x)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	best := placement{}
	for _, o := range options {
		k := o.t.Node
		if p.reserved[k] != "" || p.Links[k] != o.t {
			continue
		}
		o.score += 2 * p.used[k]
		if best.writer == "" || o.score < best.score || o.score == best.score && k < best.t.Node {
			best = o
		}
	}
	if best.writer != "" {
		p.reserved[best.t.Node] = d.ID
		p.used[best.t.Node]++
	}
	return best.t, best.writer, nil
}
func (w *poolJob) save(d link.Dispatch, state string) error {
	l := w.log
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	c := &l.Jobs[w.index]
	if c.Dispatch == d && c.State == state {
		return nil
	}
	c.Dispatch = d
	c.State = state
	return l.persist()
}
func sleepPool(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
func (w *poolJob) Run(parent context.Context, q agent.Request, _ func(agent.Step)) (agent.Result, error) {
	var none agent.Result
	if w.log == nil {
		return none, changed
	}
	if strings.HasPrefix(w.policy, link.Borrow) {
		return w.borrow(parent, q)
	}
	l := w.log
	p := l.p
	m := l.m
	ctx, cancel := context.WithDeadline(parent, l.Until)
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	base, e := team.Head(ctx, q.Repo)
	if e != nil || base != l.Base {
		return none, changed
	}
	inputs, e := team.ExportInputs(ctx, q.Repo, sensitivePath)
	if e != nil {
		return none, e
	}
	a, e := p.store.Put(inputs.Patch, inputs.Files)
	if e != nil {
		return none, e
	}
	m.mu.Lock()
	c := l.Jobs[w.index]
	m.mu.Unlock()
	d := link.Dispatch{ID: rand.Text(), Repo: w.repo, Base: base, Scope: c.Scope, Goal: q.Description, Input: a, Context: limited(scrub(q.Handoff), 4800)}
	if c.Dispatch.ID != "" {
		d.ID = c.Dispatch.ID
		d.Node = c.Dispatch.Node
		d.Member = c.Dispatch.Member
		if d != c.Dispatch {
			return none, changed
		}
	}
	if e = w.save(d, "queued"); e != nil {
		return none, e
	}
	var t trust
	release := func() {
		m.mu.Lock()
		if p.reserved[t.Node] == d.ID {
			delete(p.reserved, t.Node)
		}
		m.mu.Unlock()
	}
	defer release()
	// Persist the choice before sending any payload. After an ambiguous
	// response we can only query this exact worker and ticket.
	for pause := 2 * time.Second; d.Node == ""; pause = min(30*time.Second, pause*2) {
		t, d.Member, e = w.pick(ctx, d)
		if e != nil {
			return none, e
		}
		if t.Node == "" {
			if !sleepPool(ctx, pause) {
				return none, ctx.Err()
			}
			continue
		}
		d.Node = t.Node
		if e = w.save(d, "queued"); e != nil {
			return none, e
		}
	}
	m.mu.Lock()
	t = p.Links[d.Node]
	p.reserved[d.Node] = d.ID
	m.mu.Unlock()
	if t.Endpoint == "" || !slices.Contains(l.Targets, t.Node) {
		return none, changed
	}
	done := false
	defer func() {
		if !done && p.ctx.Err() == nil {
			go func() {
				stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, _ = link.Direct(stop, t.Endpoint, t.Node, p.Key, link.Query{Op: "cancel", ID: d.ID})
			}()
		}
	}()
	var patch []byte
	var result link.PeerResult
	for delay := time.Second; ctx.Err() == nil; {
		result, patch, e = w.collect(ctx, t, d)
		if e == nil {
			break
		}
		if !errors.Is(e, link.ErrNetwork) {
			return none, e
		}
		if e = w.save(d, "offline"); e != nil {
			return none, e
		}
		if !sleepPool(ctx, delay) {
			return none, ctx.Err()
		}
		delay = min(12*time.Second, 2*delay)
	}
	if ctx.Err() != nil {
		return none, ctx.Err()
	}
	pub, _ := hex.DecodeString(d.Node)
	if result.ID != d.ID || scrub(result.Note) != result.Note || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, receipt(d, result), result.Signature) || link.Describe(patch, result.Output.Files) != result.Output {
		return none, changed
	}
	m.mu.Lock()
	authorized := p.Links[t.Node] == t && time.Now().Before(t.Until) && !p.closing
	m.mu.Unlock()
	if !authorized {
		return none, changed
	}
	if e = team.ReceivePeer(ctx, q.Repo, base, c.Scope, patch, sensitivePath); e != nil {
		return none, e
	}
	w.execution = team.Execution{ID: d.ID, Base: base, Member: d.Member, Host: t.Node, PatchSHA256: result.Output.Digest}
	done = true
	return agent.Result{AgentOutput: result.Note}, nil
}

func (w *poolJob) progress(n, total int) {
	l := w.log
	l.m.mu.Lock()
	c := &l.Jobs[w.index]
	c.Sent, c.Size = n, total
	l.m.mu.Unlock()
}
func (w *poolJob) collect(ctx context.Context, t trust, d link.Dispatch) (link.PeerResult, []byte, error) {
	var none link.PeerResult
	l := w.log
	p := l.p
	call := func(q link.Query) (link.Reply, error) {
		l.m.mu.Lock()
		ok := p.Links[t.Node] == t && time.Now().Before(t.Until) && !p.closing
		l.m.mu.Unlock()
		if !ok {
			return link.Reply{}, changed
		}
		q.ID = d.ID
		return link.Direct(ctx, t.Endpoint, t.Node, p.Key, q)
	}
	v, e := call(link.Query{Op: "claim", Job: &d})
	if e != nil {
		return none, nil, e
	}
	if v.State == "busy" {
		return none, nil, link.ErrNetwork
	}
	for v.State == "interrupted" {
		if e = w.save(d, "interrupted"); e != nil {
			return none, nil, e
		}
		if !sleepPool(ctx, 2*time.Second) {
			return none, nil, ctx.Err()
		}
		v, e = call(link.Query{Op: "status"})
		if e != nil {
			return none, nil, e
		}
	}
	if v.State == "queued" {
		if d.Input.Size > 0 {
			if e = w.save(d, "transfer"); e != nil {
				return none, nil, e
			}
			ack, err := call(link.Query{Op: "put", Block: &link.Chunk{}})
			if err != nil {
				return none, nil, err
			}
			if ack.Block == nil || ack.Block.Offset < 0 || ack.Block.Offset > d.Input.Size {
				return none, nil, changed
			}
			for off := ack.Block.Offset; off < d.Input.Size; {
				b, err := p.store.Read(d.Input, off)
				if err != nil {
					return none, nil, err
				}
				ack, err = call(link.Query{Op: "put", Block: &link.Chunk{Offset: off, Data: b}})
				if err != nil {
					return none, nil, err
				}
				if ack.Block == nil || ack.Block.Offset != off+len(b) {
					return none, nil, changed
				}
				off = ack.Block.Offset
				w.progress(off, d.Input.Size)
			}
		}
		v, e = call(link.Query{Op: "start"})
		if e != nil {
			return none, nil, e
		}
		if v.State == "busy" {
			return none, nil, link.ErrNetwork
		}
	}
	if e = w.save(d, "running"); e != nil {
		return none, nil, e
	}
	for polls := 0; v.State == "running"; polls++ {
		if !sleepPool(ctx, min(12, 1+time.Duration(polls/30))*time.Second) {
			return none, nil, ctx.Err()
		}
		v, e = call(link.Query{Op: "status"})
		if e != nil {
			return none, nil, e
		}
	}
	if v.State == "interrupted" || v.State == "queued" {
		return none, nil, link.ErrNetwork
	}
	if v.State != "ready" || v.Result == nil || v.Result.State != "ready" || v.Result.Output.Size == 0 {
		return none, nil, errInterrupted
	}
	r := *v.Result
	if e = w.save(d, "transfer"); e != nil {
		return none, nil, e
	}
	owner := t.Node + d.ID
	off, e := p.store.Append(owner, r.Output, 0, nil)
	for e == nil && off < r.Output.Size {
		chunk, err := call(link.Query{Op: "get", Block: &link.Chunk{Offset: off}})
		if err != nil {
			return none, nil, err
		}
		if chunk.Block == nil || chunk.Block.Offset != off || len(chunk.Block.Data) == 0 {
			return none, nil, changed
		}
		off, e = p.store.Append(owner, r.Output, off, chunk.Block.Data)
		w.progress(off, r.Output.Size)
	}
	if e != nil {
		return none, nil, e
	}
	patch, e := p.store.Get(r.Output)
	return r, patch, e
}

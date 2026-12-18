package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/forge"
	"woody/internal/link"
	"woody/internal/team"
)

// The coordinator is the sole publisher. Its grant-scoped Issue panel holds
// exactly one live capability per job. Retire it BEFORE waking the worker.
type remoteJob struct {
	origin                          team.Execution
	model                           *Model
	local                           agent.Agent
	member, node, peer, repo, scope string
	ticket                          *link.Dispatch
	reply                           chan []byte
	taken                           bool
}

func (j *remoteJob) Execution() team.Execution { return j.origin }
func (j *remoteJob) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{j.scope}, nil
}
func (j *remoteJob) Run(ctx context.Context, q agent.Request, _ func(agent.Step)) (agent.Result, error) {
	head, e := team.Head(ctx, q.Repo)
	if e != nil {
		return agent.Result{}, e
	}
	t := &link.Dispatch{ID: rand.Text(), Node: j.node, Member: j.peer, Repo: j.repo, Base: head, Scope: j.scope, Goal: q.Description}
	m := j.model
	m.mu.Lock()
	j.origin = team.Execution{ID: t.ID, Base: head, Member: j.member}
	j.ticket = t
	j.reply = make(chan []byte, 1)
	m.mu.Unlock()
	m.poke()
	defer func() { m.mu.Lock(); j.ticket = nil; m.mu.Unlock() }()
	select {
	case <-ctx.Done():
		return agent.Result{}, ctx.Err()
	case patch := <-j.reply:
		if ctx.Err() != nil {
			return agent.Result{}, ctx.Err()
		}
		if patch == nil {
			q.SystemPrompt += "\n用户已收回远端执行权。忽略旧主机未验证的结果，从当前基准重新实施。"
			if _, e = j.local.Plan(ctx, q); e != nil {
				return agent.Result{}, e
			}
			return j.local.Run(ctx, q, nil)
		}
		e = team.ReceivePeer(ctx, q.Repo, head, j.scope, patch, sensitivePath)
		if e == nil {
			j.origin.Host, j.origin.Member = j.node, j.peer
			digest := sha256.Sum256(patch)
			j.origin.PatchSHA256 = hex.EncodeToString(digest[:])
		}
		return agent.Result{}, e
	}
}
func (d *pullPanel) settle(q link.GitHubRequest) error {
	if d.plan == nil || !d.working || q.Result == nil || q.Number < 1 || q.Number > len(d.plan.Jobs) {
		return changed
	}
	w, ok := d.plan.Jobs[q.Number-1].Worker.(*remoteJob)
	if !ok || w.ticket == nil || w.ticket.ID != q.Result.ID {
		return changed
	}
	patch := q.Result.Patch
	takeover := q.Action == "takeover"
	if takeover && len(patch) != 0 || !takeover && (len(patch) == 0 || len(patch) > team.PeerLimit) {
		return changed
	}
	if !takeover {
		key, err := hex.DecodeString(w.node)
		if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, receipt(*w.ticket, patch), q.Result.Signature) {
			return changed
		}
	}
	w.taken = takeover
	w.ticket = nil
	if takeover {
		patch = nil
	}
	w.reply <- patch
	return nil
}

// Results are only retrievable through the initiating grant. Retain terminal
// IDs until revocation so lost acknowledgements cannot start another process.
type peerRun struct {
	device *link.Device
	job    link.Dispatch
	cancel context.CancelFunc
	lease  *time.Timer
	result link.PeerResult
}

func (m *Model) peerBusy() bool {
	for _, r := range m.sharing.peers {
		if r.result.State == "running" {
			return true
		}
	}
	return false
}

var nodeKey = regexp.MustCompile("^[a-f0-9]{64}$")

// The Companion pins the worker's per-share public key at plan confirmation.
// A relay cannot substitute a patch, scope, base, member or execution ID.
func receipt(job link.Dispatch, patch []byte) []byte {
	data, _ := json.Marshal([]any{"woody/dispatch/v1", job.ID, job.Node, job.Member, job.Repo, job.Base, job.Scope, job.Goal, sha256.Sum256(patch)})
	return data
}

var peerKey = regexp.MustCompile("^[A-Za-z0-9]{26}$")

func (m *Model) peerCommand(device *link.Device, q link.GitHubRequest) (link.GitHubView, error) {
	var v link.GitHubView
	if q.Dispatch == nil || !peerKey.MatchString(q.Dispatch.ID) {
		return v, changed
	}
	job := *q.Dispatch
	r := m.sharing.peers[job.ID]
	if r != nil {
		if device != r.device {
			return v, changed
		}
		for _, p := range m.permissions {
			if p.Task == job.ID && p.active() && p.canPreview() {
				clean := func(s string) string {
					if p.Repo != "" {
						s = strings.ReplaceAll(s, p.Repo, "<worktree>")
					}
					return scrub(s)
				}
				v.Tool = &link.ToolRequest{ID: p.id, Kind: clean(p.Kind), Title: clean(p.Title), Input: clean(p.Input)}
				if q.Action == "peer-allow" || q.Action == "peer-deny" {
					if q.Body != p.id || !p.decide(q.Action == "peer-allow") {
						return v, changed
					}
					v.Tool = nil
				}
				break
			}
		}
		switch q.Action {
		case "peer-start":
			if job != r.job {
				return v, changed
			}
		case "peer-read", "peer-allow", "peer-deny":
			if r.result.State == "running" {
				r.lease.Reset(2 * time.Minute)
			}
		case "peer-stop":
			r.cancel()
			r.result.Patch = nil
			if r.result.State != "running" {
				r.result.State = "closed"
			}
		default:
			return v, changed
		}
		result := r.result
		v.Result = &result
		return v, nil
	}
	if q.Action == "peer-read" {
		v.Result = &link.PeerResult{ID: job.ID, State: "waiting"}
		return v, nil
	}
	if q.Action != "peer-start" || job.Node == "" || job.Node != m.sharing.node || !m.canSwitchRepo() || q.Revision != m.workRevision(m.linkView()) || len(m.sharing.peers) >= 64 || !slices.Contains(m.writers(), job.Member) {
		return v, changed
	}
	if job.Scope == "" || len(job.Scope) > 512 || sensitivePath(job.Scope) || strings.TrimSpace(job.Goal) == "" || len(job.Goal) > 8500 || strings.ContainsRune(job.Scope+job.Goal, 0) || scrub(job.Goal) != job.Goal {
		return v, forge.ErrInvalid
	}
	worker, _ := m.workerFor(job.Member)
	path, key := m.repoPath, m.sharing.signer
	ctx, cancel := context.WithDeadline(context.Background(), minDeadline(device.Expires, time.Now().Add(30*time.Minute)))
	r = &peerRun{job: job, device: device, cancel: cancel, result: link.PeerResult{ID: job.ID, State: "running"}}
	r.lease = time.AfterFunc(2*time.Minute, cancel)
	m.sharing.peers[job.ID] = r
	result := r.result
	v.Result = &result
	go func() {
		defer cancel()
		var patch []byte
		var err error
		if !forge.SameRepository(ctx, path, job.Repo) {
			err = errors.New("仓库不匹配")
		} else {
			patch, err = team.ExecutePeer(ctx, path, job.Base, job.ID, job.Scope, job.Goal, worker, sensitivePath)
		}
		m.mu.Lock()
		r.lease.Stop()
		switch {
		case ctx.Err() != nil:
			r.result.State = "closed"
		case err != nil:
			r.result.State = "failed"
			r.result.Problem = err.Error()
		default:
			r.result.State = "ready"
			r.result.Patch = patch
			r.result.Signature = ed25519.Sign(key, receipt(job, patch))
		}
		m.mu.Unlock()
		m.poke()
	}()
	return v, nil
}
func minDeadline(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

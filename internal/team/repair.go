package team

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/deps"
)

var ErrRepairOwner = errors.New("请核对返修负责人和文件范围")

type repairPart struct {
	job      Job
	files    []string
	evidence []json.RawMessage
}

// Only the successful worker's actual published files can be routed. Never
// infer a writer from a reviewer suggestion, a path prefix or a display name.
func (b *Batch) repairParts(task, evidence string) ([]repairPart, error) {
	var rows []json.RawMessage
	if task == "" || task != b.reviewTask || len(b.Contributions) != len(b.Jobs) || json.Unmarshal([]byte(evidence), &rows) != nil || len(rows) == 0 {
		return nil, ErrRepairOwner
	}
	parts := make([]repairPart, len(b.Jobs))
	for _, row := range rows {
		var f struct{ File string }
		if json.Unmarshal(row, &f) != nil || f.File == "" {
			return nil, ErrRepairOwner
		}
		owner := -1
		for i, c := range b.Contributions {
			if !slices.Contains(c.Files, f.File) {
				continue
			}
			if owner != -1 || c.Host != "" || b.Jobs[i].Role != deps.Write {
				return nil, ErrRepairOwner
			}
			owner = i
		}
		if owner < 0 {
			return nil, ErrRepairOwner
		}
		j := b.Jobs[owner]
		actual := b.Contributions[owner].Member
		if actual != j.Member {
			k := slices.IndexFunc(j.Backups, func(c Candidate) bool { return c.Member == actual })
			if k < 0 {
				return nil, ErrRepairOwner
			}
			backup := j.Backups[k]
			j.Name, j.Worker, j.Member = backup.Name, backup.Worker, backup.Member
		}
		if _, remote := j.Worker.(interface{ Execution() Execution }); remote {
			return nil, ErrRepairOwner
		}
		if j.Scope != "" && f.File != j.Scope && !strings.HasPrefix(f.File, j.Scope+"/") {
			return nil, ErrRepairOwner
		}
		j.Backups = nil
		p := &parts[owner]
		p.job = j
		if !slices.Contains(p.files, f.File) {
			p.files = append(p.files, f.File)
		}
		p.evidence = append(p.evidence, row)
	}
	return parts, nil
}

func (b *Batch) RepairOwners(task, evidence string) ([]string, error) {
	parts, err := b.repairParts(task, evidence)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range parts {
		if len(p.files) > 0 {
			out = append(out, p.job.Name)
		}
	}
	return out, nil
}

// HEAD must stay pinned even though the reviewed working copy is dirty.
func (b *Batch) checkRepairBase(ctx context.Context, repo string) error {
	for _, item := range []struct {
		want string
		args []string
	}{
		{b.reviewBase.head, []string{"rev-parse", "HEAD"}},
		{b.reviewBase.branch, []string{"rev-parse", "--abbrev-ref", "HEAD"}},
	} {
		data, err := git(ctx, repo, nil, item.args...)
		if err != nil || strings.TrimSpace(string(data)) != item.want {
			return ErrRepairOwner
		}
	}
	if _, err := git(ctx, repo, nil, "diff", "--cached", "--quiet", "HEAD", "--"); err != nil {
		return ErrRepairOwner
	}
	return nil
}

func (b *Batch) repair(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	var result agent.Result
	parts, err := b.repairParts(req.TaskID, req.ReviewEvidence)
	if err != nil || req.Verification.Skip || b.checkRepairBase(ctx, req.Repo) != nil {
		return result, ErrRepairOwner
	}
	base, err := baseline.CaptureBaseline(req.Repo)
	if err != nil || base.ID != req.BaselineID {
		return result, ErrRepairOwner
	}
	if req.OnTraceActive != nil {
		req.OnTraceActive()
	}
	dir, err := os.MkdirTemp("", "woody-repair-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(dir)
	bare := filepath.Join(dir, "origin.git")
	if _, err = git(ctx, dir, nil, "clone", "--bare", "--quiet", "--", req.Repo, bare); err != nil {
		return result, err
	}
	merge := filepath.Join(dir, "merge")
	if _, err = git(ctx, bare, nil, "worktree", "add", "--quiet", "--detach", merge, b.reviewBase.head); err != nil {
		return result, err
	}
	// Reconstruct just the previously delivered changes, never copy unrelated
	// untracked files or project secrets from the working directory.
	root, err := os.OpenRoot(merge)
	if err != nil {
		return result, err
	}
	defer root.Close()
	seen := map[string]bool{}
	for _, c := range b.Contributions {
		for _, name := range c.Files {
			if seen[name] {
				continue
			}
			seen[name] = true
			f, exists := base.Files[name]
			if f.IsLink {
				return result, ErrRepairOwner
			}
			old, e := root.ReadFile(name)
			if e != nil && !os.IsNotExist(e) {
				return result, e
			}
			if !exists && os.IsNotExist(e) {
				continue
			}
			if err = publishFile(root, change{name: name, before: old, existed: e == nil, after: f.Content, exists: exists}); err != nil {
				return result, err
			}
		}
	}
	if _, err = git(ctx, merge, nil, "add", "-A", "--", "."); err != nil {
		return result, err
	}
	tree, err := git(ctx, merge, nil, "write-tree")
	if err != nil {
		return result, err
	}
	start := strings.TrimSpace(string(tree))
	step := func(name, status string) {
		if emit != nil {
			emit(agent.Step{StepID: name, Status: status})
		}
	}
	var summary []string
	for i, p := range parts {
		if len(p.files) == 0 {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("worker-%d", i))
		if _, err = git(ctx, bare, nil, "worktree", "add", "--quiet", "--detach", path, b.reviewBase.head); err != nil {
			return result, err
		}
		// Earlier owners run first in graph order. No worker receives another
		// owner's instructions, outputs, or a publisher callback.
		current, e := git(ctx, merge, nil, "write-tree")
		if e != nil {
			return result, e
		}
		if _, err = git(ctx, path, nil, "read-tree", "--reset", "-u", strings.TrimSpace(string(current))); err != nil {
			return result, err
		}
		data, _ := json.Marshal(p.evidence)
		q := req
		q.ReviewEvidence, q.Allowed = string(data), p.files
		title := fmt.Sprintf("#%d · %s", i+1, p.job.Name)
		notify := func(status string) {
			if b.Update != nil {
				b.Update(req.TaskID, i, p.job.Member, status, title)
			}
		}
		notify("running")
		step(title, "started")
		out, e := runJob(ctx, path, q, i, p.job, nil, nil, 0, "")
		if e == nil {
			for _, name := range out.Files {
				if !slices.Contains(p.files, name) {
					e = ErrRepairOwner
					break
				}
			}
		}
		if e == nil {
			e = apply(ctx, merge, out.patch)
		}
		if e != nil {
			notify("failed")
			step(title, "failed")
			return result, e
		}
		notify("assembled")
		step(title, "done")
		summary = append(summary, title+" · "+out.note)
	}
	changes, err := collect(ctx, merge, start, base)
	if err != nil {
		return result, err
	}
	step("go-test", "started")
	code, tail, err := req.Verification.Verify(ctx, merge)
	if err != nil {
		return result, err
	}
	if code == 0 {
		step("go-test", "done")
	} else {
		step("go-test", "failed")
	}
	result.AgentOutput = strings.Join(summary, "\n")
	result.TestCommand, result.TestExit, result.OutputTail = req.Verification.Label(), &code, tail
	if err = b.checkRepairBase(ctx, req.Repo); err != nil {
		return result, err
	}
	return result, deliverChanges(ctx, req, base, changes)
}

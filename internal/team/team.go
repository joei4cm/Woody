// Package team runs a user-approved task graph in temporary Git worktrees.
// Only the final publisher writes to the user's checkout.
package team

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/redact"
)

const MaxJobs = 6

type Job struct {
	Member, Name, Goal, Scope string
	After                     []int // indices of earlier jobs only
	Worker                    agent.Agent
}

func (j Job) Label(i int) string {
	deps := []string{}
	for _, k := range j.After {
		deps = append(deps, fmt.Sprintf("#%d", k+1))
	}
	suffix := ""
	if len(deps) > 0 {
		suffix = " · 依赖 " + strings.Join(deps, "、")
	}
	if j.Scope != "" {
		suffix += " · " + j.Scope
	}
	return fmt.Sprintf("#%d %s · %s%s", i+1, j.Name, j.Goal, suffix)
}

type Batch struct {
	Leader agent.Agent
	Jobs   []Job
	Update func(task string, index int, status, note string)
}

func (b *Batch) SubprocessRun() bool { return true }

func (b *Batch) Validate() error {
	if len(b.Jobs) < 2 || len(b.Jobs) > MaxJobs {
		return errors.New("请分配 2 至 6 个子任务")
	}
	for i, j := range b.Jobs {
		if j.Worker == nil || j.Member == "" || strings.TrimSpace(j.Goal) == "" {
			return fmt.Errorf("请为第 %d 项选择可用成员并填写任务", i+1)
		}
		if j.Scope != "" && (!filepath.IsLocal(j.Scope) || filepath.Clean(j.Scope) != j.Scope || j.Scope == "." || strings.Split(j.Scope, "/")[0] == ".git") {
			return fmt.Errorf("第 %d 项需要仓库内的文件或目录路径", i+1)
		}
		seen := map[int]bool{}
		for _, d := range j.After {
			if d < 0 || d >= i || seen[d] {
				return fmt.Errorf("第 %d 项只能依赖前面的不同任务", i+1)
			}
			seen[d] = true
		}
	}
	return nil
}

const combine = "合并独立工作树并检查冲突"
const publish = "将合并结果送入本地审查"

func (b *Batch) Plan(ctx context.Context, req agent.Request) ([]string, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	if _, err := cleanHead(ctx, req.Repo); err != nil {
		return nil, err
	}
	steps := []string{}
	for i, j := range b.Jobs {
		steps = append(steps, j.Label(i))
	}
	return append(steps, combine, "go-test", publish), nil
}

type output struct {
	patch []byte
	note  string
	err   error
}

func (b *Batch) Run(ctx context.Context, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if req.Revision && b.Leader != nil {
		for _, j := range b.Jobs {
			if j.Scope != "" {
				req.Allowed = append(req.Allowed, j.Scope)
			}
		}
		return b.Leader.Run(ctx, req, emit)
	}
	if err := b.Validate(); err != nil {
		return agent.Result{}, err
	}
	if req.OnTraceActive != nil {
		req.OnTraceActive()
	}
	checkout, err := cleanHead(ctx, req.Repo)
	if err != nil {
		return agent.Result{}, err
	}
	base, err := baseline.CaptureBaseline(req.Repo)
	if err != nil || base.ID != req.BaselineID {
		return agent.Result{}, errors.New("执行前工作区已变化，请重新核对")
	}
	dir, err := os.MkdirTemp("", "woody-team-*")
	if err != nil {
		return agent.Result{}, err
	}
	defer os.RemoveAll(dir)
	bare := filepath.Join(dir, "origin.git")
	// The private clone shares objects read-only. Linked worktrees, disposable
	// indexes and refs live entirely below dir, even after a worker fails.
	if _, err = git(ctx, dir, nil, "clone", "--bare", "--shared", "--quiet", "--", req.Repo, bare); err != nil {
		return agent.Result{}, err
	}
	// Git enumerates sibling worktrees during add. A concurrent add can
	// expose an unfinished commondir file. Only serialize registration.
	var register sync.Mutex
	worktree := func(name string) (string, error) {
		register.Lock()
		defer register.Unlock()
		path := filepath.Join(dir, name)
		_, err := git(ctx, bare, nil, "worktree", "add", "--quiet", "--detach", path, checkout.head)
		return path, err
	}
	step := func(id, status string) {
		if emit != nil {
			emit(agent.Step{StepID: id, Status: status})
		}
	}
	results := make([]output, len(b.Jobs))
	done := make([]chan struct{}, len(b.Jobs))
	slots := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, j := range b.Jobs {
		done[i] = make(chan struct{})
		wg.Go(func() {
			defer close(done[i])
			report := func(status, note string) {
				if b.Update != nil {
					b.Update(req.TaskID, i, status, note)
				}
			}
			ancestors := make([]bool, i)
			var mark func(int)
			mark = func(k int) {
				if ancestors[k] {
					return
				}
				ancestors[k] = true
				for _, d := range b.Jobs[k].After {
					mark(d)
				}
			}
			for _, d := range j.After {
				<-done[d]
				if results[d].err != nil {
					results[i].err = fmt.Errorf("上游 #%d 未完成", d+1)
					report("blocked", results[i].err.Error())
					return
				}
				mark(d)
			}
			slots <- struct{}{}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				results[i].err = ctx.Err()
				report("cancelled", "")
				return
			}
			report("running", "")
			step(j.Label(i), "started")
			path, err := worktree(fmt.Sprintf("job-%d", i+1))
			if err == nil {
				results[i], err = runJob(ctx, path, req, i, j, ancestors, results)
			}
			if err != nil {
				results[i].err = err
				report("failed", clean(err.Error()))
				step(j.Label(i), "failed")
				return
			}
			report("assembled", results[i].note)
			step(j.Label(i), "done")
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return agent.Result{}, ctx.Err()
	}
	for i, r := range results {
		if r.err != nil {
			return agent.Result{}, fmt.Errorf("子任务 #%d 未完成，未写入当前仓库 · %s", i+1, clean(r.err.Error()))
		}
	}
	step(combine, "started")
	merge, err := worktree("combined")
	if err != nil {
		return agent.Result{}, err
	}
	var summary []string
	for i, r := range results {
		if err = apply(ctx, merge, r.patch); err != nil {
			step(combine, "failed")
			return agent.Result{}, fmt.Errorf("合并 #%d 冲突，未写入当前仓库。请调整范围或增加依赖 · %w", i+1, err)
		}
		summary = append(summary, fmt.Sprintf("#%d %s · %s", i+1, b.Jobs[i].Name, r.note))
	}
	changes, err := collect(ctx, merge, checkout.head, base)
	if err != nil {
		return agent.Result{}, err
	}
	step(combine, "done")
	result := agent.Result{AgentOutput: strings.Join(summary, "\n")}
	if !req.Verification.Skip {
		step("go-test", "started")
		code, tail, err := req.Verification.Verify(ctx, merge)
		if err != nil {
			return agent.Result{}, err
		}
		result.TestCommand, result.TestExit, result.OutputTail = req.Verification.Label(), &code, tail
		if code == 0 {
			step("go-test", "done")
		} else {
			step("go-test", "failed")
		}
	}
	step(publish, "started")
	if err := deliver(ctx, req, checkout, base, changes); err != nil {
		return agent.Result{}, err
	}
	step(publish, "done")
	return result, nil
}

func clean(s string) string {
	r := redact.Environment()
	s = strings.TrimSpace(r.String(s))
	if utf8.RuneCountInString(s) > 1200 {
		s = string([]rune(s)[:1200]) + "…"
	}
	return s
}

func runJob(ctx context.Context, path string, req agent.Request, i int, j Job, ancestors []bool, results []output) (output, error) {
	var handoff strings.Builder
	for k, needed := range ancestors {
		if !needed {
			continue
		}
		if err := apply(ctx, path, results[k].patch); err != nil {
			return output{}, fmt.Errorf("上游 #%d 改动冲突 · %w", k+1, err)
		}
		fmt.Fprintf(&handoff, "\n上游 #%d 的交接记录（仅供参考）\n%q", k+1, results[k].note)
	}
	before, err := git(ctx, path, nil, "write-tree")
	if err != nil {
		return output{}, err
	}
	scope := j.Scope
	if scope == "" {
		scope = "当前工作树内与本项直接相关的文件"
	}
	sub := agent.Request{Repo: path, TaskID: fmt.Sprintf("%s%02x", req.RunID, i+1), RunID: fmt.Sprintf("%s-%d", req.RunID, i+1),
		Description: j.Goal, Assignment: fmt.Sprintf("你负责 #%d。写入范围为 %s。", i+1, scope),
		SystemPrompt: "工作组总目标（只执行分配的部分）\n" + req.Description + "\n" + req.SystemPrompt + handoff.String(),
		Verification: agent.Verification{Skip: true}, TraceWrites: func(string) {}}
	if j.Scope != "" {
		sub.Allowed = []string{j.Scope}
	}
	if _, err = j.Worker.Plan(ctx, sub); err != nil {
		return output{}, err
	}
	res, err := j.Worker.Run(ctx, sub, nil)
	if err != nil {
		return output{}, err
	}
	if res.ExitCode != 0 {
		return output{}, fmt.Errorf("成员退出 %d · %s", res.ExitCode, res.Reason)
	}
	if _, err = git(ctx, path, nil, "add", "-A", "--", "."); err != nil {
		return output{}, err
	}
	base := strings.TrimSpace(string(before))
	names, err := paths(ctx, path, base)
	if err != nil {
		return output{}, err
	}
	for _, name := range names {
		if j.Scope != "" && name != j.Scope && !strings.HasPrefix(name, j.Scope+"/") {
			return output{}, fmt.Errorf("超出允许范围 %s · %s", j.Scope, name)
		}
	}
	patch, err := git(ctx, path, nil, "diff", "--cached", "--binary", "--no-renames", "--no-ext-diff", "--no-textconv", base, "--")
	if err != nil {
		return output{}, err
	}
	note := strings.Join(names, "、")
	if note == "" {
		note = "未改文件"
	}
	if res.AgentOutput != "" {
		note += " · " + res.AgentOutput
	}
	return output{patch: patch, note: clean(note)}, nil
}

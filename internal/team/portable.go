package team

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"woody/internal/agent"
	"woody/internal/baseline"
)

// Portable runs a trusted CLI in a disposable Git checkout, without sharing
// an index, hooks, history or hard links. This is not an OS sandbox.
type Portable struct {
	agent.Agent
	Private func(string) bool
}

func (p Portable) SubprocessRun() bool { return false }
func (p Portable) Plan(ctx context.Context, q agent.Request) ([]string, error) {
	if prefix, err := git(ctx, q.Repo, nil, "rev-parse", "--show-prefix"); err != nil || len(bytes.TrimSpace(prefix)) != 0 {
		return nil, errors.New("请打开 Git 仓库根目录")
	}
	if _, err := p.Agent.Plan(ctx, q); err != nil {
		return nil, err
	}
	return []string{"Git · Worktree", "edit", "go-test"}, nil
}

func (p Portable) Run(ctx context.Context, q agent.Request, emit func(agent.Step)) (agent.Result, error) {
	if q.Disposable {
		return p.Agent.Run(ctx, q, emit)
	}
	var res agent.Result
	if q.OnTraceActive != nil {
		q.OnTraceActive()
	}
	base, err := baseline.CaptureBaseline(q.Repo)
	if err != nil || base.ID != q.BaselineID {
		return res, errors.New("执行前工作区已变化，请重新核对")
	}
	dir, err := os.MkdirTemp("", "woody-isolated-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dir)
	status := func(id, state string) {
		if emit != nil {
			emit(agent.Step{StepID: id, Status: state})
		}
	}
	status("Git · Worktree", "started")
	// Seed the exact current versions (including uncommitted edits), but never
	// include ignored secrets, local environment files or symlink targets.
	files, err := git(ctx, q.Repo, nil, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return res, err
	}
	for _, name := range strings.Split(string(files), "\x00") {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		f, ok := base.Files[name]
		if !ok || f.IsLink || p.Private(name) || !filepath.IsLocal(name) {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return res, err
		}
		mode := os.FileMode(0600)
		if info, e := os.Lstat(filepath.Join(q.Repo, name)); e == nil && info.Mode()&0111 != 0 {
			mode = 0700
		}
		if err = os.WriteFile(target, f.Content, mode); err != nil {
			return res, err
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-f", "--", "."}, {"-c", "user.name=Woody", "-c", "user.email=local@invalid", "commit", "--no-gpg-sign", "--allow-empty", "-qm", "snapshot"}} {
		if _, err = git(ctx, dir, nil, args...); err != nil {
			return res, err
		}
	}
	seed, err := baseline.CaptureBaseline(dir)
	if err != nil {
		return res, err
	}
	status("Git · Worktree", "done")
	sub := q
	sub.Repo, sub.Origin, sub.Disposable = dir, q.Repo, true
	sub.BaselineID = seed.ID
	sub.TraceWrites, sub.OnPublished, sub.OnTraceActive, sub.OnTraceLost = nil, nil, nil, nil
	sub.Verification.Skip = true
	sub.SystemPrompt += "\n当前为临时 Git 副本，不含原始历史、隐藏文件和凭据。只修改普通源码，验证由主机负责。"
	res, err = p.Agent.Run(ctx, sub, emit)
	if err != nil || res.ExitCode != 0 {
		return res, err
	}
	after, err := baseline.CaptureBaseline(dir)
	if err != nil {
		return res, err
	}
	var edits []Edit
	for name, f := range after.Files {
		old, ok := seed.Files[name]
		if !ok || f.IsLink || !bytes.Equal(f.Content, old.Content) {
			if f.IsLink || p.Private(name) || !utf8.Valid(f.Content) || bytes.IndexByte(f.Content, 0) >= 0 {
				return res, errors.New("文件工具仅支持不含敏感信息的普通文本文件")
			}
			edits = append(edits, Edit{Path: name, Before: old.Content, After: f.Content, Create: !ok})
		}
	}
	for name, old := range seed.Files {
		if _, ok := after.Files[name]; !ok {
			edits = append(edits, Edit{Path: name, Before: old.Content, Delete: true})
		}
	}
	if !q.Verification.Skip {
		status("go-test", "started")
		code, tail, e := q.Verification.Verify(ctx, dir)
		if e != nil {
			return res, e
		}
		res.TestCommand, res.OutputTail, res.TestExit = q.Verification.Label(), tail, &code
		if code == 0 {
			// The pre-test candidate must still be the source that was tested.
			tested, e := baseline.CaptureBaseline(dir)
			if e != nil {
				return res, e
			}
			for name, want := range after.Files {
				got, ok := tested.Files[name]
				if !ok || got.IsLink || !bytes.Equal(got.Content, want.Content) {
					return res, errors.New("测试期间文件发生变化")
				}
			}
			for _, change := range edits {
				if _, ok := tested.Files[change.Path]; ok && change.Delete {
					return res, errors.New("测试期间文件发生变化")
				}
			}
			status("go-test", "done")
		} else {
			status("go-test", "failed")
		}
	}
	// Only publish the pre-test candidate. Never import build output or let
	// a CLI change outside the copied set overwrite an existing local file.
	if err = Publish(ctx, q, base, edits); err != nil {
		return res, err
	}
	return res, nil
}

type Edit struct {
	Path           string
	Before, After  []byte
	Create, Delete bool
}

// Publish preflights the complete batch, including collisions and changed
// parent paths. The session records each successful write for guarded undo.
func Publish(ctx context.Context, q agent.Request, base baseline.Baseline, edits []Edit) error {
	if q.BaselineID != "" && base.ID != q.BaselineID {
		return errors.New("等待回复时工作区已改变，请重新核对")
	}
	if ok, _ := baseline.BaselineEqual(q.Repo, base); !ok {
		return errors.New("等待回复时工作区已改变，请重新核对")
	}
	root, err := os.OpenRoot(q.Repo)
	if err != nil {
		return err
	}
	defer root.Close()
	slices.SortFunc(edits, func(a, b Edit) int { return strings.Compare(a.Path, b.Path) })
	key := func(path string) string {
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			return strings.ToLower(path)
		}
		return path
	}
	seen := map[string]bool{}
	for _, e := range edits {
		path := e.Path
		if !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path || strings.Contains(path, "\\") || strings.Contains(path, ":") || path == "." || seen[key(path)] || e.Delete && e.Create {
			return errors.New("无效的改动路径")
		}
		seen[key(path)] = true
		for _, part := range strings.Split(path, "/") {
			if strings.EqualFold(part, ".git") {
				return errors.New("无效的改动路径")
			}
		}
		old, exists := base.Files[path]
		if exists == e.Create || old.IsLink || !bytes.Equal(old.Content, e.Before) {
			return errors.New("等待回复时工作区已改变，请重新核对")
		}
		if e.Create {
			if _, err = root.Lstat(path); !os.IsNotExist(err) {
				return errors.New("无效的改动路径")
			}
		}
		for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
			if seen[key(filepath.ToSlash(parent))] {
				return errors.New("无效的改动路径")
			}
			info, err := root.Lstat(parent)
			if err == nil && !info.IsDir() || err != nil && !os.IsNotExist(err) {
				return errors.New("无效的改动路径")
			}
		}
	}
	if q.OnTraceActive != nil {
		q.OnTraceActive()
	}
	for _, e := range edits {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := publishFile(root, change{name: e.Path, before: e.Before, after: e.After, existed: !e.Create, exists: !e.Delete}); err != nil {
			return err
		}
		q.Published(e.Path, e.After, !e.Delete)
	}
	return nil
}

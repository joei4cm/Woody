package team

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"woody/internal/agent"
	"woody/internal/baseline"
)

func git(ctx context.Context, dir string, input []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s · %w · %s", args[0], err, clean(stderr.String()))
	}
	return out, nil
}

type revision struct{ head, branch string }

func cleanHead(ctx context.Context, repo string) (revision, error) {
	prefix, err := git(ctx, repo, nil, "rev-parse", "--show-prefix")
	if err != nil || len(bytes.TrimSpace(prefix)) != 0 {
		return revision{}, errors.New("请打开 Git 仓库根目录")
	}
	head, err := git(ctx, repo, nil, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return revision{}, err
	}
	if _, err = git(ctx, repo, nil, "diff", "--quiet", "HEAD", "--"); err != nil {
		return revision{}, errors.New("协作基于 HEAD，请先处理已跟踪文件的本地改动")
	}
	if _, err = git(ctx, repo, nil, "diff", "--cached", "--quiet", "HEAD", "--"); err != nil {
		return revision{}, errors.New("请先处理暂存区的改动")
	}
	branch, err := git(ctx, repo, nil, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return revision{}, err
	}
	return revision{strings.TrimSpace(string(head)), strings.TrimSpace(string(branch))}, nil
}

func apply(ctx context.Context, path string, patch []byte) error {
	if len(patch) == 0 {
		return nil
	}
	_, err := git(ctx, path, patch, "apply", "--index", "--whitespace=nowarn", "-")
	return err
}

func paths(ctx context.Context, path, ref string) ([]string, error) {
	data, err := git(ctx, path, nil, "diff", "--cached", "--no-renames", "--name-only", "-z", ref, "--")
	if err != nil || len(data) == 0 {
		return nil, err
	}
	names := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	for _, name := range names {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || strings.Split(name, "/")[0] == ".git" {
			return nil, errors.New("无效的改动路径")
		}
	}
	return names, nil
}

type change struct {
	name            string
	before, after   []byte
	existed, exists bool
}

// Collect only tracked patch results before running project tests. Generated
// test artifacts must never be imported into the user's checkout.
func collect(ctx context.Context, path, head string, base baseline.Baseline) ([]change, error) {
	names, err := paths(ctx, path, head)
	if err != nil {
		return nil, err
	}
	var changes []change
	for _, name := range names {
		f, exists := base.Files[name]
		change := change{name: name, before: f.Content, existed: exists}
		old, err := git(ctx, path, nil, "ls-tree", "-z", head, "--", ":(literal)"+name)
		if err != nil {
			return nil, err
		}
		if (len(old) > 0) != exists || f.IsLink {
			return nil, fmt.Errorf("本地路径已占用或类型不支持 · %s", name)
		}
		if exists {
			data, err := git(ctx, path, nil, "show", head+":"+name)
			if err != nil || !bytes.Equal(data, f.Content) || !bytes.HasPrefix(old, []byte("100644 ")) {
				return nil, fmt.Errorf("基准内容不同或不是普通文件 · %s", name)
			}
		}
		for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
			if _, ok := base.Files[dir]; ok {
				return nil, fmt.Errorf("父路径已占用 · %s", dir)
			}
		}
		full := filepath.Join(path, name)
		info, err := os.Lstat(full)
		if err == nil {
			if !info.Mode().IsRegular() || info.Mode().Perm()&0111 != 0 {
				return nil, fmt.Errorf("只支持普通非可执行文件 · %s", name)
			}
			change.after, err = os.ReadFile(full)
			if err != nil {
				return nil, err
			}
			change.exists = true
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// A worker never receives the publisher's trace callbacks. Each completed
// write in the real checkout gets exactly one credit for the normal undo gate.
func deliver(ctx context.Context, req agent.Request, head revision, base baseline.Baseline, changes []change) error {
	current, err := cleanHead(ctx, req.Repo)
	if err != nil || current != head {
		return errors.New("分支、提交或已跟踪文件已变化，未写入协作结果")
	}
	if ok, _ := baseline.BaselineEqual(req.Repo, base); !ok {
		return errors.New("协作期间工作区已变化，未写入协作结果")
	}
	root, err := os.OpenRoot(req.Repo)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, c := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := publishFile(root, c); err != nil {
			return err
		}
		if req.TraceWrites != nil {
			req.TraceWrites(c.name)
		}
	}
	return nil
}

// Stage each replacement beside its destination. A failed write cannot
// truncate an existing file or modify an inode shared through a hard link.
func publishFile(root *os.Root, c change) error {
	var tmp string
	if c.exists {
		dir := filepath.Dir(c.name)
		if err := root.MkdirAll(dir, 0755); err != nil {
			return err
		}
		tmp = filepath.Join(dir, ".woody-"+rand.Text())
		f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer root.Remove(tmp)
		_, err = f.Write(c.after)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	if !c.existed {
		if err := root.Chmod(tmp, 0644); err != nil {
			return err
		}
		// Link fails atomically if a new user file appeared since preflight.
		return root.Link(tmp, c.name)
	}
	info, err := root.Lstat(c.name)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("文件已变化 · %s", c.name)
	}
	data, err := root.ReadFile(c.name)
	if err != nil || !bytes.Equal(data, c.before) {
		return fmt.Errorf("内容已变化 · %s", c.name)
	}
	if !c.exists {
		return root.Remove(c.name)
	}
	if err := root.Chmod(tmp, info.Mode().Perm()); err != nil {
		return err
	}
	return root.Rename(tmp, c.name)
}

// Replace publishes an approved edit if the file still matches the snapshot.
func Replace(root *os.Root, name string, before, after []byte) error {
	return publishFile(root, change{name: name, before: before, after: after, existed: true, exists: true})
}

// ReviewExcerpt includes only staged textual differences from this batch.
// Do not expose hidden paths or other sensitive files to the reviewer.
func ReviewExcerpt(ctx context.Context, repo string, exclude func(string) bool) (string, error) {
	names, err := paths(ctx, repo, "HEAD")
	if err != nil {
		return "", err
	}
	var data strings.Builder
	for _, name := range names {
		if exclude(name) {
			data.WriteString("已略过受保护路径。\n")
			continue
		}
		patch, err := git(ctx, repo, nil, "diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-renames", "--unified=2", "HEAD", "--", ":(literal)"+name)
		if err != nil {
			return "", err
		}
		if bytes.Contains(patch, []byte("Binary files ")) {
			data.WriteString("已略过二进制内容。\n")
			continue
		}
		if data.Len()+len(patch) > 12000 {
			data.WriteString("差异过长，部分文件未纳入复核。\n")
			break
		}
		data.Write(patch)
	}
	if data.Len() == 0 {
		return "没有文件差异", nil
	}
	return data.String(), nil
}

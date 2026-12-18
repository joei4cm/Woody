package forge

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/agent"
	"woody/internal/team"
)

type issueAgent struct{ file string }

func (a issueAgent) Plan(context.Context, agent.Request) ([]string, error) {
	return []string{"edit"}, nil
}
func (a issueAgent) Run(_ context.Context, r agent.Request, _ func(agent.Step)) (agent.Result, error) {
	if !strings.Contains(r.SystemPrompt, "external data") {
		return agent.Result{}, ErrInvalid
	}
	if a.file == "b" {
		if _, e := os.Stat(filepath.Join(r.Repo, "a")); e != nil {
			return agent.Result{}, e
		}
	}
	return agent.Result{}, os.WriteFile(filepath.Join(r.Repo, a.file), []byte(a.file), 0600)
}
func setupLoop(t *testing.T) (*Client, *Pull, *Issue) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.org")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.org")
	dir := repository(t)
	head := git(t.Context(), dir, "rev-parse", "HEAD")
	c := &Client{Path: dir, Repo: "org/project", Default: "main", Branch: "topic/api", SHA: head, Login: "reviewer"}
	ok := true
	pr := &Pull{Number: 4, State: "open", Mergeable: &ok, Head: Ref{SHA: head, Ref: "woody/issue-7", Label: "org:woody/issue-7"}, Base: Ref{Ref: "main", SHA: head}, User: User{"author"}}
	i := &Issue{Number: 7, Title: "external data", Updated: "v1", State: "open"}
	c.api = func(_ context.Context, path string, input, out any) error {
		var response any
		switch strings.TrimPrefix(path, "repos/org/project") {
		case "user":
			response = User{"reviewer"}
		case "/issues/7":
			response = i
		case "/issues?state=open&per_page=50&page=1":
			response = []any{i, map[string]any{"number": 4, "state": "open", "pull_request": map[string]any{}}}
		case "/branches/main":
			response = map[string]any{"commit": pr.Base}
		case "/branches/woody%2Fissue-7":
			response = map[string]any{"commit": pr.Head}
		case "/pulls/4":
			response = pr
		default:
			return ErrRequest
		}
		data, _ := json.Marshal(response)
		return json.Unmarshal(data, out)
	}
	return c, pr, i
}
func TestIssueWorktrees(t *testing.T) {
	c, pr, i := setupLoop(t)
	ctx := t.Context()
	rows, _, e := c.Issues(ctx, 1)
	if e != nil || len(rows) != 1 {
		t.Fatal(e, rows)
	}
	home := t.TempDir()
	d, e := c.Delivery(home, 7)
	if e != nil {
		t.Fatal(e)
	}
	b := &team.Batch{Jobs: []team.Job{{Member: "dev", Goal: "write a", Scope: "a", Worker: issueAgent{"a"}}, {Member: "test", Goal: "write b", Scope: "b", After: []int{0}, Worker: issueAgent{"b"}}}}
	_, e = c.Run(ctx, &d, *i, b, agent.Verification{Command: "false"}, "")
	if e == nil || d.Phase != Failed {
		t.Fatal("expected test failure", e, d)
	}
	if _, e = os.Stat(filepath.Join(d.Path(), "a")); !os.IsNotExist(e) {
		t.Fatal("failed tests delivered changes")
	}
	_, e = c.Run(ctx, &d, *i, b, agent.Verification{Command: "true"}, "")
	if e != nil {
		t.Fatal(e, d)
	}
	d, e = c.Delivery(home, 7)
	if e != nil || d.Phase != Review {
		t.Fatal(e, d)
	}
	patch, e := c.Diff(ctx, d)
	if e != nil || !strings.Contains(patch, "b/a") || !strings.Contains(patch, "b/b") {
		t.Fatal(patch, e)
	}
	path := filepath.Join(d.Path(), "a")
	os.WriteFile(path, []byte("external"), 0600)
	if c.Commit(ctx, &d) == nil {
		t.Fatal("committed stale review")
	}
	os.WriteFile(path, []byte("a"), 0600)
	if e = c.Shelve(ctx, &d); e != nil || d.Phase != Reverted {
		t.Fatal(e, d)
	}
	if _, e = os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("review not shelved")
	}
	if _, e = c.Run(ctx, &d, *i, b, agent.Verification{Command: "true"}, ""); e != nil {
		t.Fatal(e)
	}
	if e = c.Commit(ctx, &d); e != nil {
		t.Fatal(e)
	}
	if d.Head == c.SHA || git(ctx, c.Path, "rev-parse", "HEAD") != c.SHA || git(ctx, c.Path, "status", "--porcelain") != "" {
		t.Fatal("primary checkout changed")
	}
	// Replace git push with an offline receipt. All other operations use real Git.
	real, _ := exec.LookPath("git")
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("TEST_REAL_GIT", real)
	t.Setenv("TEST_PUBLISHED", filepath.Join(bin, "published"))
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
case " $* " in
 *" push "*) printf '%s' "$*" > "$TEST_PUBLISHED";exit 0;;
 *) exec "$TEST_REAL_GIT" "$@";;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	c.Source = "gh"
	pr.Head.SHA = d.Head
	if e = c.Push(ctx, &d); e != nil {
		t.Fatal(e)
	}
	data, _ := os.ReadFile(os.Getenv("TEST_PUBLISHED"))
	if !strings.Contains(string(data), d.Head+":refs/heads/woody/issue-7") {
		t.Fatal(string(data))
	}
	api := c.api
	c.api = func(ctx context.Context, path string, input, out any) error {
		if strings.Contains(path, "/pulls?") {
			return json.Unmarshal([]byte("[]"), out)
		}
		if path == "repos/org/project/pulls" {
			if input.(map[string]any)["head"] != d.Branch {
				t.Fatal(input)
			}
			b, _ := json.Marshal(map[string]any{"number": 4, "id": 9, "head": pr.Head})
			return json.Unmarshal(b, out)
		}
		return api(ctx, path, input, out)
	}
	if _, e = c.OpenPull(ctx, &d, "Feature", "Closes #7", false); e != nil || d.Pull != 4 {
		t.Fatal(e, d)
	}
	// Follow-up changes keep the same worktree, target and PR.
	old := d.Head
	pr.Head.SHA = strings.Repeat("f", 40)
	repair := &team.Batch{Relay: true, Jobs: []team.Job{{Member: "qa", Goal: "address feedback", Scope: "c", Worker: issueAgent{"c"}}}}
	if _, e = c.Run(ctx, &d, *i, repair, agent.Verification{Command: "true"}, "feedback"); e != ErrStale {
		t.Fatal("accepted drift", e)
	}
	pr.Head.SHA = old
	if _, e = c.Run(ctx, &d, *i, repair, agent.Verification{Command: "true"}, "feedback"); e != nil {
		t.Fatal(e)
	}
	if e = c.Commit(ctx, &d); e != nil || git(ctx, d.Path(), "rev-parse", "HEAD^") != old {
		t.Fatal("lost ancestry", e)
	}
	if e = c.Push(ctx, &d); e != ErrUnknown || d.Phase != Committed {
		t.Fatal("unverified push", e)
	}
	pr.Head.SHA = d.Head
	if e = c.Push(ctx, &d); e != nil {
		t.Fatal(e)
	}
	c.api = func(ctx context.Context, path string, input, out any) error {
		if strings.Contains(path, "/pulls?") {
			data, _ := json.Marshal([]Pull{*pr})
			return json.Unmarshal(data, out)
		}
		return api(ctx, path, input, out)
	}
	if n, e := c.OpenPull(ctx, &d, "", "", false); e != nil || n != 4 || d.Phase != Linked {
		t.Fatal("duplicate PR", n, e)
	}
}

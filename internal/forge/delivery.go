package forge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/team"
)

const (
	Plan      = "planned"
	Running   = "running"
	Failed    = "failed"
	Reverted  = "reverted"
	Review    = "reviewing"
	Committed = "committed"
	Pushed    = "pushed"
	Linked    = "linked"
	Merged    = "merged"
)

type Assignment struct {
	Member, Scope, Goal, Criteria string
	AfterPrevious                 bool
}
type Evidence struct {
	Job int
	team.Execution
	Criterion, Scope   string
	Files              []string
	Required, Accepted bool
}

type Delivery struct {
	Evidence                                                   []Evidence
	IssueDigest                                                string
	Number, Pull                                               int
	Repo, Base, Branch, Head, Tree, Phase, Task, Test, TestDir string
	Jobs                                                       []Assignment
	dir, home                                                  string
}

func (c *Client) Delivery(home string, n int) (Delivery, error) {
	var d Delivery
	if n <= 0 || !filepath.IsAbs(home) {
		return d, ErrInvalid
	}
	key := sha256.Sum256([]byte(c.Repo + "\x00" + filepath.Clean(c.Path)))
	root := filepath.Join(home, "deliveries", fmt.Sprintf("%x", key[:12]), strconv.Itoa(n))
	branch := fmt.Sprintf("woody/issue-%d", n)
	data, e := os.ReadFile(filepath.Join(root, "task.json"))
	if errors.Is(e, os.ErrNotExist) {
		d = Delivery{Repo: c.Repo, Number: n, Branch: branch, Base: c.Default, Phase: Plan}
	} else if e != nil || json.Unmarshal(data, &d) != nil || d.Number != n || d.Repo != c.Repo || d.Branch != branch || d.Base != c.Default || len(d.Jobs) > team.MaxJobs {
		return Delivery{}, ErrTree
	}
	d.dir, d.home = root, home
	if d.Phase == Running {
		d.Phase = Failed
	}
	return d, nil
}
func (d Delivery) Path() string { return filepath.Join(d.dir, "worktree") }
func (d Delivery) Save() error {
	if d.dir == "" || os.MkdirAll(d.dir, 0700) != nil {
		return ErrTree
	}
	b, e := json.MarshalIndent(d, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(d.dir, ".state-*")
	if e != nil {
		return ErrTree
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if f.Close() != nil || e != nil || os.Rename(f.Name(), filepath.Join(d.dir, "task.json")) != nil {
		return ErrTree
	}
	return nil
}

func (d Delivery) check(ctx context.Context, c *Client) error {
	path := d.Path()
	w, e := workspace(ctx, path)
	if e != nil || w.Repo != c.Repo || d.Repo != c.Repo || w.Branch != d.Branch || !sha.MatchString(d.Head) || w.SHA != d.Head {
		return ErrTree
	}
	common := func(p string) string { return git(ctx, p, "rev-parse", "--path-format=absolute", "--git-common-dir") }
	if a := common(path); a == "" || a != common(c.Path) {
		return ErrTree
	}
	return nil
}
func treeGit(ctx context.Context, path string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = path
	cmd.WaitDelay = 2 * time.Second
	if cmd.Run() != nil {
		return ErrTree
	}
	return nil
}

func (d Delivery) matches(p Pull, head string) bool {
	owner, _, _ := strings.Cut(d.Repo, "/")
	return (d.Pull == 0 || d.Pull == p.Number) && p.State == "open" && p.Base.Ref == d.Base && p.Head.Ref == d.Branch && p.Head.SHA == head && strings.EqualFold(p.Head.Label, owner+":"+d.Branch)
}
func (c *Client) checkPublication(ctx context.Context, d Delivery) error {
	i, err := c.Issue(ctx, d.Number)
	if err != nil {
		return err
	}
	if i.State != "open" {
		return ErrClosed
	}
	if d.IssueDigest != "" && d.IssueDigest != issueDigest(i) {
		return ErrStale
	}
	if d.Pull != 0 {
		p, err := c.get(ctx, d.Pull)
		if err != nil {
			return err
		}
		if !d.matches(p, d.Head) && !d.matches(p, git(ctx, d.Path(), "rev-parse", d.Head+"^")) {
			return ErrStale
		}
	}
	return nil
}
func issueDigest(i Issue) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(i.Title+"\x00"+i.Body)))
}

func (c *Client) prepare(ctx context.Context, d *Delivery, i Issue) error {
	if e := c.verify(ctx); e != nil {
		return e
	}
	current, e := c.Issue(ctx, d.Number)
	if e != nil {
		return e
	}
	if current.State != "open" || current.Updated != i.Updated || i.Number != d.Number {
		return ErrClosed
	}
	if d.Head == "" {
		base, e := c.branch(ctx, d.Base)
		if e != nil {
			return e
		}
		if git(ctx, c.Path, "rev-parse", "--verify", base+"^{commit}") != base {
			return ErrFetch
		}
		if e = treeGit(ctx, c.Path, "worktree", "add", "--quiet", "-b", d.Branch, d.Path(), base); e != nil {
			return e
		}
		d.Head = base
		if e = d.Save(); e != nil {
			return e
		}
	}
	if e = d.check(ctx, c); e != nil {
		return e
	}
	if d.Pull != 0 {
		p, e := c.get(ctx, d.Pull)
		if e != nil {
			return e
		}
		if !d.matches(p, d.Head) {
			return ErrStale
		}
	}
	if err := treeGit(ctx, d.Path(), "diff", "--quiet", "HEAD", "--"); err != nil {
		return err
	}
	d.IssueDigest = issueDigest(current)
	return nil
}

var ErrFetch = errors.New("请先更新本地默认分支")
var ErrCommit = errors.New("请检查 Git 提交身份和工作树")
var ErrPushFailed = errors.New("推送失败，请检查权限与远端分支")

// Do not let a stale second panel overwrite a newer task.json, even when
// the checkout still points to the same uncommitted base.
func (c *Client) currentTask(d Delivery) bool {
	live, e := c.Delivery(d.home, d.Number)
	return e == nil && live.dir == d.dir && live.Task == d.Task && live.Phase == d.Phase &&
		live.Head == d.Head && live.Tree == d.Tree && live.Pull == d.Pull &&
		live.Test == d.Test && live.TestDir == d.TestDir && live.IssueDigest == d.IssueDigest &&
		reflect.DeepEqual(live.Evidence, d.Evidence)
}

// Run uses exactly the same isolated DAG as the collaboration canvas.
// The primary checkout, including its index, is never the delivery target.
func (c *Client) Run(ctx context.Context, d *Delivery, i Issue, b *team.Batch, v agent.Verification, feedback string) (res agent.Result, err error) {
	if !c.currentTask(*d) || d.Phase != Plan && d.Phase != Failed && d.Phase != Reverted && d.Phase != Linked {
		return res, ErrStale
	}
	if v.Skip || b == nil || len(b.Jobs) == 0 || b.Validate() != nil {
		return res, ErrInvalid
	}
	if err = d.Save(); err != nil {
		return res, err
	}
	if err = c.prepare(ctx, d, i); err != nil {
		return res, err
	}
	key := make([]byte, 16)
	if _, err = rand.Read(key); err != nil {
		return res, err
	}
	d.Evidence = nil
	d.Task = hex.EncodeToString(key)
	d.Phase, d.Tree, d.Test, d.TestDir = Running, "", v.Label(), v.Directory
	if err = d.Save(); err != nil {
		return res, err
	}
	defer func() {
		if err != nil {
			d.Phase = Failed
		}
		if e := d.Save(); e != nil {
			err = e
		}
	}()
	base, e := baseline.CaptureBaseline(d.Path())
	if e != nil {
		return res, e
	}
	req := agent.Request{TaskID: d.Task, RunID: d.Task, Repo: d.Path(), BaselineID: base.ID, Description: fmt.Sprintf("GitHub Issue #%d", i.Number), SystemPrompt: agent.IssueContext(i.Title, i.Body, feedback), Verification: v}
	b.RequirePass = true
	var names []string
	req.TraceWrites = func(name string) { names = append(names, name) }
	if _, err = b.Plan(ctx, req); err != nil {
		return res, err
	}
	res, err = b.Run(ctx, req, nil)
	if err != nil {
		return res, err
	}
	if res.TestExit == nil || *res.TestExit != 0 || !sha.MatchString(b.VerifiedTree) || len(names) == 0 {
		return res, ErrTests
	}
	if err = d.check(ctx, c); err != nil {
		return res, err
	}
	args := append([]string{"--literal-pathspecs", "add", "-A", "--"}, names...)
	if err = treeGit(ctx, d.Path(), args...); err != nil {
		return res, err
	}
	if git(ctx, d.Path(), "write-tree") != b.VerifiedTree {
		return res, ErrTree
	}
	for k, part := range b.Contributions {
		j := b.Jobs[k]
		criteria := ""
		if k < len(d.Jobs) {
			criteria = strings.TrimSpace(d.Jobs[k].Criteria)
		}
		rows := []string{j.Goal}
		if criteria != "" {
			rows = strings.Split(criteria, "\n")
		}
		for _, line := range rows {
			if line = strings.TrimSpace(line); line != "" {
				d.Evidence = append(d.Evidence, Evidence{Job: k + 1, Criterion: line, Execution: part.Execution, Scope: j.Scope, Files: part.Files, Required: criteria != ""})
			}
		}
	}
	d.Tree, d.Phase = b.VerifiedTree, Review
	return res, nil
}

func (c *Client) Diff(ctx context.Context, d Delivery) (string, error) {
	if !c.currentTask(d) || d.Phase != Review || d.check(ctx, c) != nil || !sha.MatchString(d.Tree) || git(ctx, d.Path(), "write-tree") != d.Tree || treeGit(ctx, d.Path(), "diff", "--quiet", "--") != nil {
		return "", ErrTree
	}
	text := git(ctx, d.Path(), "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--full-index", d.Head, d.Tree, "--")
	if len(text) == 0 || len(text) > 64<<20 {
		return "", ErrTree
	}
	return text, nil
}

// Shelve only the verified, staged changes in the dedicated checkout.
// Reject drift and keep a recoverable Git stash for a rejected review.
func (c *Client) Shelve(ctx context.Context, d *Delivery) error {
	if _, err := c.Diff(ctx, *d); err != nil {
		return err
	}
	if e := treeGit(ctx, d.Path(), "stash", "push", "--staged", "--message", fmt.Sprintf("Woody issue #%d · %.10s", d.Number, d.Tree)); e != nil {
		return e
	}
	if git(ctx, d.Path(), "rev-parse", "refs/stash^{tree}") != d.Tree || git(ctx, d.Path(), "write-tree") != git(ctx, d.Path(), "rev-parse", "HEAD^{tree}") {
		return ErrTree
	}
	d.Evidence = nil
	d.Phase, d.Tree = Reverted, ""
	return d.Save()
}

// Create a commit from the reviewed tree. CAS the dedicated branch and retain
// the commit on push failure so retries never create duplicate commits.
func (c *Client) Commit(ctx context.Context, d *Delivery) error {
	return c.CommitReviewed(ctx, d, nil)
}

// Every explicit criterion needs its own human decision. A successful test
// suite only attests to the combined tree. Never infer individual coverage.
func (d Delivery) Ready(checked []bool) bool {
	for i, row := range d.Evidence {
		if row.Required && !row.Accepted && (i >= len(checked) || !checked[i]) {
			return false
		}
	}
	return true
}
func (c *Client) CommitReviewed(ctx context.Context, d *Delivery, checked []bool) error {
	if !d.Ready(checked) {
		return ErrReview
	}
	if _, e := c.Diff(ctx, *d); e != nil {
		return e
	}
	if e := c.checkPublication(ctx, *d); e != nil {
		return e
	}
	msg := fmt.Sprintf("Resolve #%d", d.Number)
	if d.Pull != 0 {
		msg = fmt.Sprintf("Address feedback for #%d", d.Number)
	}
	next := git(ctx, d.Path(), "commit-tree", d.Tree, "-p", d.Head, "-m", msg)
	if !sha.MatchString(next) {
		return ErrCommit
	}
	if e := treeGit(ctx, d.Path(), "update-ref", "refs/heads/"+d.Branch, next, d.Head); e != nil {
		return e
	}
	d.Evidence = append([]Evidence(nil), d.Evidence...)
	for k := range d.Evidence {
		d.Evidence[k].Accepted = true
	}
	d.Head, d.Phase = next, Committed
	return d.Save()
}

// Push only the reviewed object. Reject alternate push destinations and
// never use force. HTTPS credential helpers receive no token in argv.
func (c *Client) Push(ctx context.Context, d *Delivery) error {
	if !c.currentTask(*d) || d.Phase != Committed || d.check(ctx, c) != nil || git(ctx, d.Path(), "rev-parse", "HEAD^{tree}") != d.Tree {
		return ErrTree
	}
	if e := c.verify(ctx); e != nil {
		return e
	}
	if e := c.checkPublication(ctx, *d); e != nil {
		return e
	}
	remote, e := Repository(git(ctx, d.Path(), "remote", "get-url", "--push", "--all", "origin"))
	if e != nil || remote != c.Repo {
		return ErrRemote
	}
	args := []string{"-c", "http.followRedirects=false", "-c", "credential.helper="}
	switch c.Source {
	case "gh":
		args = append(args, "-c", "credential.https://github.com.helper=!gh auth git-credential")
	case "GITHUB_TOKEN", "GH_TOKEN":
		args = append(args, "-c", `credential.https://github.com.helper=!f() { if test "$1" = get; then printf 'username=x-access-token\npassword=%s\n' "$`+c.Source+`"; fi; }; f`)
	default:
		return ErrAuth
	}
	args = append(args, "push", "--porcelain", "origin", d.Head+":refs/heads/"+d.Branch)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = d.Path()
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	cmd.WaitDelay = time.Second * 2
	pushErr := cmd.Run()
	if h, e := c.branch(ctx, d.Branch); e != nil || h != d.Head {
		if pushErr != nil {
			return ErrPushFailed
		}
		return ErrUnknown
	}
	d.Phase = Pushed
	return d.Save()
}

func (c *Client) OpenPull(ctx context.Context, d *Delivery, title, body string, draft bool) (int, error) {
	if !c.currentTask(*d) || d.Phase != Pushed || d.check(ctx, c) != nil {
		return 0, ErrTree
	}
	if e := c.checkPublication(ctx, *d); e != nil {
		return 0, e
	}
	n, e := c.FindPull(ctx, d.Branch)
	if e != nil {
		return 0, e
	}
	if n == 0 {
		if d.Pull != 0 {
			return 0, ErrStale
		}
		linked := *c
		linked.Path, linked.Branch, linked.SHA = d.Path(), d.Branch, d.Head
		n, e = linked.Submit(ctx, Submission{Action: Create, Title: title, Body: body, Base: d.Base, Draft: draft})
		if e != nil {
			return 0, e
		}
	}
	p, e := c.get(ctx, n)
	if e != nil {
		return 0, e
	}
	if !d.matches(p, d.Head) {
		return 0, ErrStale
	}
	d.Pull, d.Phase = n, Linked
	return n, d.Save()
}

// Match the repository on a worker without acquiring GitHub credentials.
func SameRepository(ctx context.Context, path, repo string) bool {
	name, e := Repository(git(ctx, path, "remote", "get-url", "origin"))
	return e == nil && strings.EqualFold(name, repo)
}

// Unchanged gates recovery of an interrupted delivery against its issue.
func (d Delivery) Unchanged(i Issue) bool {
	return d.Number == i.Number && i.State == "open" && d.IssueDigest == issueDigest(i)
}

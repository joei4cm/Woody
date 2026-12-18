package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var (
	ErrChecks = errors.New("CI 未通过或证据不完整")
	ErrReview = errors.New("需要当前版本的独立审查")
	ErrTree   = errors.New("工作树已变更，请检查分支和文件")
	ErrTests  = errors.New("请先通过本地测试")
	ErrClosed = errors.New("Issue 已关闭或已更新")
)

type Issue struct {
	Number             int
	Title, Body, State string
	User               User
	Updated            string          `json:"updated_at"`
	PR                 json.RawMessage `json:"pull_request,omitempty"`
}

func (c *Client) Issues(ctx context.Context, page int) ([]Issue, bool, error) {
	if page < 1 {
		return nil, false, ErrInvalid
	}
	var rows []Issue
	if e := c.api(ctx, c.endpoint(fmt.Sprintf("/issues?state=open&per_page=50&page=%d", page)), nil, &rows); e != nil {
		return nil, false, e
	}
	var issues []Issue
	for _, i := range rows {
		if i.Number > 0 && len(i.PR) == 0 && i.State == "open" {
			issues = append(issues, i)
		}
	}
	return issues, len(rows) == 50, nil
}
func (c *Client) Issue(ctx context.Context, n int) (Issue, error) {
	var i Issue
	if n <= 0 {
		return i, ErrInvalid
	}
	if e := c.api(ctx, c.endpoint(fmt.Sprintf("/issues/%d", n)), nil, &i); e != nil {
		return i, e
	}
	if i.Number != n || len(i.PR) != 0 {
		return Issue{}, ErrInvalid
	}
	return i, nil
}
func (c *Client) verify(ctx context.Context) error {
	w, e := workspace(ctx, c.Path)
	if e != nil || w.Repo != c.Repo {
		return ErrStale
	}
	var u User
	if err := c.api(ctx, "user", nil, &u); err != nil {
		return err
	}
	if u.Login != c.Login {
		return ErrStale
	}
	return nil
}
func (c *Client) branch(ctx context.Context, name string) (string, error) {
	var result struct{ Commit Ref }
	if name == "" {
		return "", ErrInvalid
	}
	if err := c.api(ctx, c.endpoint("/branches/"+url.PathEscape(name)), nil, &result); err != nil {
		return "", err
	}
	if !sha.MatchString(result.Commit.SHA) {
		return "", ErrStale
	}
	return result.Commit.SHA, nil
}

type Check struct {
	Name, State, URL, Summary string
	App                       int64
}
type Report struct {
	SHA                                string
	Checks                             []Check
	Passed, Pending, Blocked, Reviewed bool
}

func (c *Client) Report(ctx context.Context, p Pull) (Report, error) {
	var r Report
	if p.Number < 1 || !sha.MatchString(p.Head.SHA) {
		return r, ErrInvalid
	}
	r.SHA = p.Head.SHA
	prefix := c.endpoint("/commits/" + r.SHA)
	var runs struct {
		Total int `json:"total_count"`
		Rows  []struct {
			Name, Status, Conclusion string
			Output                   struct{ Title, Summary string }
			App                      struct{ ID int64 }
			SHA                      string `json:"head_sha"`
			URL                      string `json:"html_url"`
		} `json:"check_runs"`
	}
	if e := c.api(ctx, prefix+"/check-runs?filter=latest&per_page=100", nil, &runs); e != nil {
		return r, e
	}
	var statuses struct {
		SHA      string
		Total    int `json:"total_count"`
		Statuses []struct {
			Context, State string
			URL            string `json:"target_url"`
		}
	}
	if e := c.api(ctx, prefix+"/status?per_page=100", nil, &statuses); e != nil {
		return r, e
	}
	if len(runs.Rows) != runs.Total || len(statuses.Statuses) != statuses.Total || statuses.SHA != r.SHA {
		return r, ErrChecks
	}
	failed := false
	add := func(name, state, link string, app int64) {
		if !strings.HasPrefix(link, "https://github.com/") {
			link = ""
		}
		r.Checks = append(r.Checks, Check{Name: name, State: state, URL: link, App: app})
		switch state {
		case "success":
		case "queued", "pending", "in_progress", "waiting", "requested":
			r.Pending = true
		default:
			failed = true
		}
	}
	for _, v := range runs.Rows {
		if v.SHA != r.SHA {
			return r, ErrStale
		}
		state := v.Status
		if state == "completed" {
			state = v.Conclusion
		}
		add(v.Name, state, v.URL, v.App.ID)
		if v.Status == "completed" && state != "success" {
			r.Checks[len(r.Checks)-1].Summary = strings.TrimSpace(fmt.Sprintf("%.180s\n%.700s", v.Output.Title, v.Output.Summary))
		}
	}
	for _, v := range statuses.Statuses {
		add(v.Context, v.State, v.URL, -1)
	}
	var reviews []Comment
	if e := c.api(ctx, c.endpoint(fmt.Sprintf("/pulls/%d/reviews?per_page=100", p.Number)), nil, &reviews); e != nil {
		return r, e
	}
	latest := map[string]Comment{}
	if len(reviews) >= 100 {
		r.Blocked = true
	}
	for _, v := range reviews {
		if v.State == "APPROVED" || v.State == "CHANGES_REQUESTED" || v.State == "DISMISSED" {
			latest[strings.ToLower(v.User.Login)] = v
		}
	}
	for login, v := range latest {
		if v.State == "CHANGES_REQUESTED" {
			r.Blocked = true
		}
		if v.State == "APPROVED" && v.Commit == r.SHA && login != "" && !strings.EqualFold(login, p.User.Login) {
			r.Reviewed = true
		}
	}
	current, e := c.get(ctx, p.Number)
	if e != nil {
		return r, e
	}
	if !sameRevision(p, current) || current.User.Login != p.User.Login {
		return r, ErrStale
	}
	r.Blocked = r.Blocked || current.User.Login == "" || current.Draft || current.State != "open" || current.Mergeable == nil || !*current.Mergeable
	r.Pending = r.Pending && !failed
	r.Passed = len(r.Checks) > 0 && !failed && !r.Pending
	return r, nil
}

// Only explicit host confirmation for an exact head and base can reach this
// path. Unknown or incomplete evidence never counts as success.
func (c *Client) Gate(ctx context.Context, p Pull, merge bool) (Report, error) {
	r, e := c.Report(ctx, p)
	if e != nil {
		return r, e
	}
	if !r.Passed || r.Blocked {
		return r, ErrChecks
	}
	if merge && !r.Reviewed {
		return r, ErrReview
	}
	return r, nil
}

type putBody map[string]any

func (c *Client) Merge(ctx context.Context, p Pull) error {
	if e := c.verify(ctx); e != nil {
		return e
	}
	if _, e := c.Gate(ctx, p, true); e != nil {
		return e
	}
	var response struct {
		Merged bool
		SHA    string
	}
	e := c.api(ctx, c.endpoint(fmt.Sprintf("/pulls/%d/merge", p.Number)), putBody{"sha": p.Head.SHA, "merge_method": "squash"}, &response)
	if e == ErrRequest {
		return ErrUnknown
	}
	if e != nil {
		return e
	}
	if !response.Merged || !sha.MatchString(response.SHA) {
		return ErrUnknown
	}
	return nil
}

func (c *Client) FindPull(ctx context.Context, branch string) (int, error) {
	owner, _, _ := strings.Cut(c.Repo, "/")
	var rows []Pull
	if e := c.api(ctx, c.endpoint("/pulls?state=all&head="+url.QueryEscape(owner+":"+branch)+"&per_page=10"), nil, &rows); e != nil {
		return 0, e
	}
	for _, v := range rows {
		if v.Head.Ref == branch && v.Base.Ref == c.Default && strings.EqualFold(v.Head.Label, owner+":"+branch) {
			return v.Number, nil
		}
	}
	return 0, nil
}

// WaitApproval is a one-shot grant for this exact head, base and check set.
// Missing runs, a new revision, review objections or cancellation revoke it.
func (c *Client) WaitApproval(ctx context.Context, p Pull, expected Report, body string, update func(Report)) (int, error) {
	s := Submission{Action: Approve, Target: p, Body: body}
	if !c.Valid(s) || expected.SHA != p.Head.SHA || len(expected.Checks) == 0 || expected.Blocked || !expected.Pending && !expected.Passed {
		return 0, ErrChecks
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	for {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		r, err := c.Gate(ctx, p, false)
		if err != nil && err != ErrChecks {
			return 0, err
		}
		if update != nil {
			update(r)
		}
		if r.Blocked || !sameChecks(r, expected) {
			return 0, ErrChecks
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if r.Passed {
			return c.Submit(ctx, s)
		}
		if !r.Pending {
			return 0, ErrChecks
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(20 * time.Second):
		}
	}
}

func sameChecks(a, b Report) bool {
	if len(a.Checks) != len(b.Checks) {
		return false
	}
	counts := map[Check]int{}
	for _, x := range a.Checks {
		x.State, x.URL, x.Summary = "", "", ""
		counts[x]++
	}
	for _, x := range b.Checks {
		x.State, x.URL, x.Summary = "", "", ""
		counts[x]--
		if counts[x] < 0 {
			return false
		}
	}
	return true
}

func (c *Client) CreateIssue(ctx context.Context, title, body string) (Issue, error) {
	var i Issue
	if strings.TrimSpace(title) == "" || len(title) > 256 || len(body) > 65536 {
		return i, ErrInvalid
	}
	if err := c.verify(ctx); err != nil {
		return i, err
	}
	e := c.api(ctx, c.endpoint("/issues"), map[string]string{"title": title, "body": body}, &i)
	if e == ErrRequest || e == nil && i.Number < 1 {
		return i, ErrUnknown
	}
	return i, e
}

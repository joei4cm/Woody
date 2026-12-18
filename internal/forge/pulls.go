package forge

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

type Ref struct{ Ref, SHA, Label string }
type Pull struct {
	Mergeable          *bool
	Merged             bool
	Number             int
	Title, Body, State string
	User               User
	Draft              bool
	Head, Base         Ref
	Changed            int `json:"changed_files"`
}
type File struct {
	Filename, Patch, Status string
	Additions, Deletions    int
}
type Comment struct {
	Commit            string `json:"commit_id"`
	User              User
	Body, State, Path string
}
type Detail struct {
	Pull
	Comments, Reviews, Inline []Comment
	Files                     []File
}

const PageSize = 30

func (c *Client) List(ctx context.Context, page int) ([]Pull, error) {
	if page < 1 {
		return nil, ErrInvalid
	}
	var rows []Pull
	err := c.api(ctx, c.endpoint(fmt.Sprintf("/pulls?state=open&per_page=%d&page=%d", PageSize, page)), nil, &rows)
	return rows, err
}
func (c *Client) get(ctx context.Context, number int) (Pull, error) {
	var p Pull
	if number <= 0 {
		return p, ErrInvalid
	}
	err := c.api(ctx, c.endpoint(fmt.Sprintf("/pulls/%d", number)), nil, &p)
	if err != nil {
		return p, err
	}
	if p.Number != number || !sha.MatchString(p.Head.SHA) || !sha.MatchString(p.Base.SHA) {
		return p, ErrRequest
	}
	return p, nil
}
func sameRevision(a, b Pull) bool {
	return a.Number == b.Number && a.Head == b.Head && a.Base == b.Base && a.State == b.State && a.Draft == b.Draft
}
func (c *Client) Read(ctx context.Context, n int) (Detail, error) {
	var d Detail
	p, e := c.get(ctx, n)
	if e != nil {
		return d, e
	}
	d.Pull = p
	for _, row := range []struct {
		path string
		data any
	}{
		{"/issues/%d/comments?per_page=100", &d.Comments},
		{"/pulls/%d/reviews?per_page=100", &d.Reviews},
		{"/pulls/%d/comments?per_page=100", &d.Inline},
		{"/pulls/%d/files?per_page=100", &d.Files},
	} {
		if e = c.api(ctx, c.endpoint(fmt.Sprintf(row.path, n)), nil, row.data); e != nil {
			return Detail{}, e
		}
	}
	// Avoid showing a patch for a different commit than the review target.
	current, e := c.get(ctx, n)
	if e != nil {
		return Detail{}, e
	}
	if !sameRevision(p, current) {
		return Detail{}, ErrStale
	}
	return d, nil
}

func (c *Client) Files(ctx context.Context, target Pull, page int) ([]File, error) {
	if page < 2 || page > 30 || target.Number < 1 {
		return nil, ErrInvalid
	}
	var files []File
	if e := c.api(ctx, c.endpoint(fmt.Sprintf("/pulls/%d/files?per_page=100&page=%d", target.Number, page)), nil, &files); e != nil {
		return nil, e
	}
	current, e := c.get(ctx, target.Number)
	if e != nil {
		return nil, e
	}
	if !sameRevision(target, current) {
		return nil, ErrStale
	}
	return files, nil
}

type Action string

const (
	Create  Action = "CREATE"
	Discuss Action = "COMMENT"
	Approve Action = "APPROVE"
	Changes Action = "REQUEST_CHANGES"
)

type Submission struct {
	Action            Action
	Target            Pull
	Title, Body, Base string
	Draft             bool
}

func (c *Client) Valid(s Submission) bool {
	if !utf8.ValidString(s.Body) || len(s.Body) > 65536 || strings.ContainsRune(s.Body, 0) {
		return false
	}
	switch s.Action {
	case Create:
		return c.Branch != "" && sha.MatchString(c.SHA) && strings.TrimSpace(s.Title) != "" && len(s.Title) <= 256 && strings.TrimSpace(s.Base) != "" && s.Base != c.Branch
	case Discuss:
		return s.Target.Number > 0 && strings.TrimSpace(s.Body) != ""
	case Approve, Changes:
		return s.Target.Number > 0 && s.Target.State == "open" && !s.Target.Draft && !strings.EqualFold(c.Login, s.Target.User.Login) && (s.Action == Approve || strings.TrimSpace(s.Body) != "")
	}
	return false
}

func (c *Client) Submit(ctx context.Context, s Submission) (int, error) {
	if !c.Valid(s) {
		return 0, ErrInvalid
	}
	loc, e := workspace(ctx, c.Path)
	if e != nil || loc.Repo != c.Repo {
		return 0, ErrStale
	}
	var user User
	if e = c.api(ctx, "user", nil, &user); e != nil {
		return 0, e
	}
	if user.Login != c.Login {
		return 0, ErrStale
	}
	n := s.Target.Number
	var path string
	var payload map[string]any
	if s.Action == Create {
		if loc.Branch != c.Branch || loc.SHA != c.SHA {
			return 0, ErrStale
		}
		var branch struct{ Commit Ref }
		if e = c.api(ctx, c.endpoint("/branches/"+url.PathEscape(c.Branch)), nil, &branch); e != nil {
			if e == ErrAccess {
				return 0, ErrPush
			}
			return 0, e
		}
		if branch.Commit.SHA != c.SHA {
			return 0, ErrPush
		}
		path = "/pulls"
		payload = map[string]any{"head": c.Branch, "base": s.Base, "title": strings.TrimSpace(s.Title), "body": s.Body, "draft": s.Draft}
	} else {
		current, err := c.get(ctx, n)
		if err != nil {
			return 0, err
		}
		if !sameRevision(s.Target, current) || current.User.Login != s.Target.User.Login {
			return 0, ErrStale
		}
		path = fmt.Sprintf("/issues/%d/comments", n)
		payload = map[string]any{"body": s.Body}
		if s.Action != Discuss {
			path = fmt.Sprintf("/pulls/%d/reviews", n)
			payload["event"], payload["commit_id"] = s.Action, current.Head.SHA
		}
	}
	if ctx.Err() != nil {
		return 0, ErrRequest
	}
	var receipt struct {
		Number int
		ID     int64
		Head   Ref
	}
	if e = c.api(ctx, c.endpoint(path), payload, &receipt); e != nil {
		if e == ErrRequest {
			e = ErrUnknown
		}
		return 0, e
	}
	if s.Action == Create {
		n = receipt.Number
		if receipt.Head.SHA != c.SHA {
			return n, ErrUnknown
		}
	}
	if n <= 0 || receipt.ID <= 0 {
		return n, ErrUnknown
	}
	return n, nil
}

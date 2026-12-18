package forge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepository(t *testing.T) {
	for _, prefix := range []string{"https://github.com/", "git@github.com:", "ssh://git@github.com/"} {
		if r, e := Repository(prefix + "owner/project.git"); e != nil || r != "owner/project" {
			t.Error(r, e)
		}
	}
	for _, s := range []string{"https://github.com.evil.invalid/org/p", "https://token@github.com/org/p", "https://github.com/org/..", "git@github.com:org/p#ref", "file:///tmp/p", "https://github.com/org/a/b"} {
		if _, e := Repository(s); e == nil {
			t.Error(s)
		}
	}
}

func repository(t *testing.T) string {
	dir := t.TempDir()
	for _, a := range [][]string{{"init", "-b", "topic/api"}, {"remote", "add", "origin", "git@github.com:org/project.git"}, {"-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "start"}} {
		cmd := exec.Command("git", a...)
		cmd.Dir = dir
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	return dir
}

func TestSubmissionScope(t *testing.T) {
	ctx := t.Context()
	dir := repository(t)
	loc, e := workspace(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	c := Client{Repo: loc.Repo, Branch: loc.Branch, SHA: loc.SHA, Login: "reviewer", Path: dir}
	pr := Pull{Number: 3, State: "open", User: User{"author"}, Head: Ref{SHA: loc.SHA}, Base: Ref{SHA: strings.Repeat("b", 40)}}
	login, upstream := "reviewer", loc.SHA
	var posts int
	var input map[string]any
	var endpoint string
	c.api = func(_ context.Context, path string, body, dst any) error {
		var response any
		switch {
		case body != nil:
			posts++
			endpoint = path
			input = body.(map[string]any)
			response = map[string]any{"id": 99, "number": 4, "head": pr.Head}
		case path == "user":
			response = User{login}
		case path == "repos/org/project/pulls/3":
			response = pr
		case path == "repos/org/project/branches/topic%2Fapi":
			response = map[string]any{"commit": Ref{SHA: upstream}}
		default:
			t.Fatal(path)
		}
		data, _ := json.Marshal(response)
		return json.Unmarshal(data, dst)
	}
	for _, a := range []Action{Discuss, Approve, Changes, Create} {
		s := Submission{Action: a, Target: pr, Title: "topic", Base: "main", Body: "message", Draft: true}
		n, e := c.Submit(ctx, s)
		if e != nil {
			t.Fatal(e)
		}
		switch a {
		case Create:
			if n != 4 || endpoint != "repos/org/project/pulls" || input["draft"] != true || input["head"] != loc.Branch {
				t.Fatal(n, endpoint, input)
			}
		case Discuss:
			if n != 3 || endpoint != "repos/org/project/issues/3/comments" || len(input) != 1 {
				t.Fatal(n, endpoint, input)
			}
		default:
			if endpoint != "repos/org/project/pulls/3/reviews" || input["commit_id"] != loc.SHA || input["event"] != a {
				t.Fatal(endpoint, input)
			}
		}
	}
	s := Submission{Action: Approve, Target: pr}
	login = "other"
	if _, e := c.Submit(ctx, s); e != ErrStale {
		t.Fatal(e)
	}
	login = c.Login
	pr.Head.SHA = strings.Repeat("e", 40)
	if _, e := c.Submit(ctx, s); e != ErrStale {
		t.Fatal(e)
	}
	s.Target.User.Login = c.Login
	if c.Valid(s) {
		t.Fatal("self-approval")
	}
	upstream = pr.Head.SHA
	if _, e := c.Submit(ctx, Submission{Action: Create, Base: "main", Title: "feature"}); e != ErrPush {
		t.Fatal(e)
	}
	if posts != 4 {
		t.Fatal("unexpected writes", posts)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestHTTPSCredentialBoundary(t *testing.T) {
	t.Setenv("GH_TOKEN", "token1")
	t.Setenv("GITHUB_TOKEN", "token2")
	src, _, e := credentials()
	if e != nil || src != "GH_TOKEN" {
		t.Fatal(src, e)
	}
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer token1" {
			t.Fatal("wrong destination")
		}
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("token1"))}, nil
	})}
	err := rest(client, "token1")(t.Context(), "user", nil, &User{})
	if err != ErrAccess || strings.Contains(err.Error(), "token1") {
		t.Fatal(err)
	}
}
func TestGHCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	script := `#!/bin/sh
test "$1 $2 $3" = 'api --hostname github.com' || exit 1
case "$*" in *secret*) exit 2;; esac
case "$4" in user) echo '{"login":"test"}';;
*) grep -q secret || exit 3;echo '{"id":42}';;
esac
`
	if e := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	src, api, e := credentials()
	if e != nil || src != "gh" {
		t.Fatal(e)
	}
	var user User
	if e = api(t.Context(), "user", nil, &user); e != nil || user.Login != "test" {
		t.Fatal(e)
	}
	var receipt struct{ ID int }
	if e = api(t.Context(), "repos/org/project/issues/1/comments", map[string]string{"body": "secret"}, &receipt); e != nil || receipt.ID != 42 {
		t.Fatal(e)
	}
}

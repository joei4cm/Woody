// Package forge is the host-only GitHub integration. Neither remote URLs nor
// repository content may select the API host, executable or credential source.
package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	ErrRemote  = errors.New("请检查 GitHub 远程仓库")
	ErrAuth    = errors.New("请登录 gh 或配置 GH_TOKEN")
	ErrAccess  = errors.New("请检查 GitHub 访问权限")
	ErrStale   = errors.New("版本已变更，请刷新")
	ErrPush    = errors.New("请先推送当前分支")
	ErrRequest = errors.New("GitHub 请求失败")
	ErrInvalid = errors.New("请检查提交内容")
	ErrUnknown = errors.New("结果未确认，请刷新后核对")
	remote     = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9._-]{1,104})/?$`)
	sha        = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func Repository(origin string) (string, error) {
	m := remote.FindStringSubmatch(origin)
	if m == nil {
		return "", ErrRemote
	}
	repo := strings.TrimSuffix(m[1], ".git")
	_, name, _ := strings.Cut(repo, "/")
	if name == "" || name == "." || name == ".." || len(name) > 100 {
		return "", ErrRemote
	}
	return repo, nil
}

func git(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	b, e := cmd.Output()
	if e != nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
}

type local struct{ Repo, Branch, SHA string }

func workspace(ctx context.Context, path string) (local, error) {
	repo, e := Repository(git(ctx, path, "config", "--local", "--get", "remote.origin.url"))
	if e != nil {
		return local{}, e
	}
	return local{repo, git(ctx, path, "symbolic-ref", "--short", "-q", "HEAD"), git(ctx, path, "rev-parse", "--verify", "HEAD")}, nil
}

type transport func(context.Context, string, any, any) error

const maxResponse = 12 << 20

type limited struct{ buf bytes.Buffer }

func (b *limited) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > maxResponse {
		return 0, ErrRequest
	}
	return b.buf.Write(p)
}

func credentials() (string, transport, error) {
	for _, key := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(key)); token != "" {
			client := &http.Client{Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			return key, rest(client, token), nil
		}
	}
	bin, e := exec.LookPath("gh")
	if e != nil {
		return "", nil, ErrAuth
	}
	return "gh", cli(bin), nil
}

func rest(client *http.Client, token string) transport {
	return func(ctx context.Context, path string, input, out any) error {
		method := "GET"
		var reader io.Reader
		if input != nil {
			method = writeMethod(input)
			data, e := json.Marshal(input)
			if e != nil {
				return ErrInvalid
			}
			reader = bytes.NewReader(data)
		}
		req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com/"+path, reader)
		if e != nil {
			return ErrRequest
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if input != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, e := client.Do(req)
		if e != nil {
			return ErrRequest
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case 401:
			return ErrAuth
		case 403, 404:
			return ErrAccess
		case 409, 422:
			return ErrInvalid
		}
		if resp.StatusCode/100 != 2 {
			return ErrRequest
		}
		data, e := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
		if e != nil || len(data) > maxResponse || json.Unmarshal(data, out) != nil {
			return ErrRequest
		}
		return nil
	}
}

func cli(bin string) transport {
	return func(ctx context.Context, path string, input, out any) error {
		args := []string{"api", "--hostname", "github.com", path}
		var data []byte
		if input != nil {
			var err error
			data, err = json.Marshal(input)
			if err != nil {
				return ErrInvalid
			}
			args = append(args, "--method", writeMethod(input), "--input", "-")
		}
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stdin = bytes.NewReader(data)
		cmd.WaitDelay = time.Second
		cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_DEBUG=", "GH_HOST=github.com")
		var stdout, diag limited
		cmd.Stdout, cmd.Stderr = &stdout, &diag
		if e := cmd.Run(); e != nil {
			switch {
			case strings.Contains(diag.buf.String(), "HTTP 401"), strings.Contains(diag.buf.String(), "gh auth login"):
				return ErrAuth
			case strings.Contains(diag.buf.String(), "HTTP 403"), strings.Contains(diag.buf.String(), "HTTP 404"):
				return ErrAccess
			case strings.Contains(diag.buf.String(), "HTTP 422"):
				return ErrInvalid
			}
			return ErrRequest
		}
		if json.Unmarshal(stdout.buf.Bytes(), out) != nil {
			return ErrRequest
		}
		return nil
	}
}

type Client struct {
	Path, Repo, Branch, SHA, Default, Login, Source string
	api                                             transport
}
type User struct{ Login string }

func Connect(ctx context.Context, path string) (*Client, error) {
	loc, e := workspace(ctx, path)
	if e != nil {
		return nil, e
	}
	source, api, e := credentials()
	if e != nil {
		return nil, e
	}
	c := &Client{Path: path, Repo: loc.Repo, Branch: loc.Branch, SHA: loc.SHA, Source: source, api: api}
	var user User
	if e = api(ctx, "user", nil, &user); e != nil {
		return nil, e
	}
	if user.Login == "" {
		return nil, ErrAuth
	}
	c.Login = user.Login
	var meta struct {
		FullName string `json:"full_name"`
		Default  string `json:"default_branch"`
	}
	if e = api(ctx, c.endpoint(""), nil, &meta); e != nil {
		return nil, e
	}
	if !strings.EqualFold(meta.FullName, c.Repo) {
		return nil, ErrRemote
	}
	c.Default = meta.Default
	return c, nil
}
func (c *Client) endpoint(suffix string) string { return "repos/" + c.Repo + suffix }
func (c *Client) URL(n int) string              { return fmt.Sprintf("https://github.com/%s/pull/%d", c.Repo, n) }

func writeMethod(body any) string {
	if _, ok := body.(putBody); ok {
		return "PUT"
	}
	return "POST"
}

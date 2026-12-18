package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"woody/internal/agent"
)

var paneID = regexp.MustCompile(`^w[0-9]+:p[0-9]+$`)

// RunPane creates its own workspace. Never type into the focused pane or
// scrape terminal contents. Only the read-only adapters may use this path.
func RunPane(ctx context.Context, bin string, args []string, prompt string) ([]byte, error) {
	unavailable := agent.Unavailable.Wrap(errors.New("请检查 Herdr 是否正在运行"))
	herdr, err := exec.LookPath("herdr")
	if err != nil || runtime.GOOS == "windows" {
		return nil, unavailable
	}
	bin, err = exec.LookPath(bin)
	if err != nil {
		return nil, err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "woody-pane-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	tokens := append([]string{bin}, args...)
	for i, v := range tokens {
		if strings.ContainsAny(v, "\r\n\x00") {
			return nil, unavailable
		}
		tokens[i] = quote(v)
	}
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "\r\n\x00") {
		return nil, unavailable
	}
	script := "cd " + quote(dir) + " || exit 1\n" + strings.Join(tokens, " ") + " <request >reply 2>errors\nprintf '%s' \"$?\" >status.tmp && mv status.tmp status\n"
	if err = root.WriteFile("run.sh", []byte(script), 0600); err != nil {
		return nil, err
	}
	if err = root.WriteFile("request", []byte(prompt), 0600); err != nil {
		return nil, err
	}
	run := func(parent context.Context, args ...string) ([]byte, error) {
		child, cancel := context.WithTimeout(parent, 8*time.Second)
		defer cancel()
		cmd := exec.CommandContext(child, herdr, args...)
		cmd.WaitDelay = time.Second
		return cmd.Output()
	}
	b, err := run(ctx, "workspace", "create", "--cwd", dir, "--label", "Woody")
	var reply struct {
		Result struct {
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
		}
	}
	if err != nil || json.Unmarshal(b, &reply) != nil || !paneID.MatchString(reply.Result.Pane.ID) {
		return nil, unavailable
	}
	id := reply.Result.Pane.ID
	defer run(context.Background(), "pane", "close", id)
	if _, err = run(ctx, "pane", "run", id, "sh "+quote(filepath.Join(dir, "run.sh"))); err != nil {
		return nil, unavailable
	}
	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	timer := time.NewTimer(10 * time.Minute)
	defer timer.Stop()
	read := func(path string) ([]byte, error) {
		f, e := root.Open(path)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, 8<<20+1))
		if len(b) > 8<<20 {
			return nil, errors.New("读取响应失败")
		}
		return b, e
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, context.DeadlineExceeded
		case <-tick.C:
			status, err := read("status")
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if string(status) != "0" {
				detail, _ := read("errors")
				return nil, agent.ClassifyCall(0, string(detail)).Wrap(errors.New("请检查 CLI 登录与版本"))
			}
			return read("reply")
		}
	}
}

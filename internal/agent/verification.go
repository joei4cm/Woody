package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"woody/internal/redact"
)

// Verification is chosen by the user, never by a model or a checked-in file.
type Verification struct {
	Command   string `json:"command"`
	Directory string `json:"directory"`
	Skip      bool   `json:"skip"`
}

func (v Verification) Label() string {
	if v.Skip {
		return ""
	}
	if strings.TrimSpace(v.Command) == "" {
		return "go test ./..."
	}
	return strings.TrimSpace(v.Command)
}

func (v Verification) Dir(repo string) (string, error) {
	dir := v.Directory
	if dir == "" {
		dir = "."
	}
	if !filepath.IsLocal(dir) {
		return "", errors.New("测试目录必须是仓库内的相对路径")
	}
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return "", err
	}
	abs, err := filepath.EvalSymlinks(filepath.Join(root, dir))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errors.New("测试目录超出当前仓库")
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", errors.New("请选择存在的目录")
	}
	return abs, nil
}

// Keep only the last output, including when a test writes continuously.
type tailBuffer []byte

func (b *tailBuffer) Write(p []byte) (int, error) {
	const limit = 16384
	n := len(p)
	if n >= limit {
		*b = append((*b)[:0], p[n-limit:]...)
	} else {
		if extra := len(*b) + n - limit; extra > 0 {
			*b = (*b)[extra:]
		}
		*b = append(*b, p...)
	}
	return n, nil
}

type verifierKey struct{}

// WithIsolatedVerifier lets an embedding runner require an isolated test
// backend. A failed backend never falls back to running candidate code locally.
func WithIsolatedVerifier(ctx context.Context, run func(context.Context, string, Verification) (int, string, error)) context.Context {
	return context.WithValue(ctx, verifierKey{}, run)
}

// Verify uses direct argv, without shell expansion. A missing test program is
// a failed check; it must not turn successful code edits into an agent failure.
func (v Verification) Verify(ctx context.Context, repo string) (int, string, error) {
	dir, err := v.Dir(repo)
	if err != nil {
		return 1, err.Error(), nil
	}
	if run, ok := ctx.Value(verifierKey{}).(func(context.Context, string, Verification) (int, string, error)); ok {
		if run == nil {
			return 1, "", errors.New("missing isolated verifier")
		}
		return run(ctx, dir, v)
	}
	commands := strings.Split(v.Label(), " && ")
	if len(commands) == 1 {
		return verifyOne(ctx, dir, commands[0])
	}
	var combined tailBuffer
	for _, command := range commands {
		if strings.TrimSpace(command) == "" {
			return 1, "请输入测试命令或选择跳过", nil
		}
	}
	for _, command := range commands {
		code, output, err := verifyOne(ctx, dir, command)
		fmt.Fprintf(&combined, "$ %s · exit %d\n%s\n", redact.Environment().String(command), code, output)
		if err != nil || code != 0 {
			return code, string(combined), err
		}
	}
	return 0, string(combined), nil
}

// NoTests identifies successful invocations with no test evidence.
func NoTests(out string) bool {
	return strings.Contains(out, "[no test files]") && !strings.Contains(out, "ok  ") || strings.Contains(out, "no tests ran")
}

type verificationEnvKey struct{}

// WithVerificationEnv limits the environment of verification subprocesses
// without changing normal project settings or model authentication.
func WithVerificationEnv(ctx context.Context, env []string) context.Context {
	return context.WithValue(ctx, verificationEnvKey{}, append([]string{}, env...))
}

func verifyOne(ctx context.Context, dir, command string) (int, string, error) {
	var err error
	args := strings.Fields(command)
	if len(args) == 0 {
		return 0, "", nil
	}
	bin := args[0]
	if bin == "go" {
		if path := os.Getenv("WOODY_GO"); path != "" {
			bin = path
		} else if _, err := os.Stat("/snap/bin/go"); err == nil {
			bin = "/snap/bin/go"
		}
	}
	timeout, cancel := context.WithTimeout(ctx, 24*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(timeout, bin, args[1:]...)
	cmd.Dir = dir
	if env, ok := ctx.Value(verificationEnvKey{}).([]string); ok {
		cmd.Env = env
	}
	cmd.WaitDelay = 2 * time.Second
	var tail tailBuffer
	cmd.Stdout = &tail
	cmd.Stderr = &tail
	err = cmd.Run()
	if ctx.Err() != nil {
		return 1, "", ctx.Err()
	}
	code := 0
	if err != nil {
		code = 1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else {
			fmt.Fprint(&tail, err)
		}
		if timeout.Err() != nil {
			fmt.Fprint(&tail, "\n测试超时")
		}
	}
	red := redact.New([]string{os.Getenv("ANTHROPIC_AUTH_TOKEN"), os.Getenv("ANTHROPIC_API_KEY"), os.Getenv("OPENAI_API_KEY")}, os.Getenv("ANTHROPIC_BASE_URL"))
	return code, red.String(strings.TrimSpace(string(tail))), nil
}

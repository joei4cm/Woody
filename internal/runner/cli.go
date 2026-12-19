package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"

	"woody/internal/agent"
)

func TracingAvailable() bool { return straceReady() }

// RunCLI shares the same per-process write evidence as the Claude adapter.
// Untraced execution requires a host-created disposable working directory.
func RunCLI(ctx context.Context, req agent.Request, bin string, args []string) (string, error) {
	cmd, activate, finish, abandon, ok := straceCommand(ctx, bin, args, req.Repo, req.TraceWrites)
	if !ok && req.Disposable {
		cmd = exec.CommandContext(ctx, bin, args...)
		cmd.Dir = req.Repo
		cmd.WaitDelay = 2 * time.Second
		activate, finish, abandon = func() {}, func() {}, func() {}
	} else if !ok {
		return "", errors.New("无法启用写入追踪，请检查 strace 与系统权限，未启动 CLI")
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		abandon()
		return "", err
	}
	if req.OnTraceActive != nil {
		req.OnTraceActive()
	}
	activate()
	err := cmd.Wait()
	finish()
	if reason := straceFailure(stderr.String()); reason != "" && req.OnTraceLost != nil {
		req.OnTraceLost(reason)
	}
	if err != nil {
		stdout.Write(stderr.Bytes())
	}
	return redactor().String(stdout.String()), err
}

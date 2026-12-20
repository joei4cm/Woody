//go:build unix

package lsp

import (
	"os/exec"
	"syscall"
)

// tsserver and its workers can outlive the stdio endpoint.
func processGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

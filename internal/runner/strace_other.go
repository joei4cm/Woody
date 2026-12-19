//go:build !linux

package runner

import (
	"context"
	"os/exec"
)

func straceReady() bool { return false }
func straceCommand(context.Context, string, []string, string, func(string)) (cmd *exec.Cmd, activate, finish, abandon func(), ok bool) {
	return nil, nil, nil, nil, false
}

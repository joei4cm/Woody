package nearby

import (
	"os/exec"
	"syscall"
)

func quiet(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

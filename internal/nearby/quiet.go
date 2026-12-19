//go:build !windows

package nearby

import "os/exec"

func quiet(*exec.Cmd) {}

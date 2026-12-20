//go:build !unix

package lsp

import "os/exec"

func processGroup(cmd *exec.Cmd) {}

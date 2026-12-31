//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// ownGroup puts the app in its own process group so its children can be killed too.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func killTree(cmd *exec.Cmd) { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

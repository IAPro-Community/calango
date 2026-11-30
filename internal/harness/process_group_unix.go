//go:build !windows

package harness

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the CLI in its own process group. A canceled turn
// can then take down the CLI and every process it spawned, instead of leaving
// descendants running after the caller gave up.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// killProcessGroup kills the CLI and its descendants. A negative pid targets
// the whole process group. Errors are ignored: the process may already be
// gone, which is the wanted outcome.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

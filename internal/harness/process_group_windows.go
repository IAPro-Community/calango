//go:build windows

package harness

import "os/exec"

// configureProcessGroup does nothing on Windows: the platform has no process
// group with the POSIX semantics. The Windows descendant cleanup depends on a
// job object and stays a pending item of the native CI matrix (issue #120).
func configureProcessGroup(cmd *exec.Cmd) {}

// killProcessGroup kills the CLI itself. Windows has no POSIX process group,
// so descendants may survive; the native CI matrix (issue #120) still has to
// prove that behavior on a Windows runner.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}

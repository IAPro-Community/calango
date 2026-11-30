//go:build !windows

package harness

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the CLI in its own process group. A canceled turn
// can then take down the CLI and every process it spawned, instead of leaving
// descendants running after the caller gave up.
//
// Temporário no host: a morte de descendentes pertence ao IAPro-SDK
// (providers/process). Enquanto o patch proposto em DEV/SDK_PATCH_PROPOSALS.md
// não é integrado, o host mantém esta mecânica mínima. Ver DEV/REGRAS_SDK_NEXUS.md.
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

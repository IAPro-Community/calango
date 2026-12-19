//go:build !windows

package harness

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the CLI in its own process group. A canceled
// command can then take down the CLI and every process it spawned, instead of
// leaving descendants running after the caller gave up.
//
// Scope: commands that are not a model turn (codex login status). Model turns
// run through the SDK runner with process.Options{ProcessGroup: true}, which
// owns this mechanics (providers/process). Temporário no host até o SDK
// expor a opção no caminho de login status: Proposta 4 em
// DEV/SDK_PATCH_PROPOSALS.md. Ver DEV/REGRAS_SDK_NEXUS.md.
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

//go:build windows

package harness

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// configureProcessGroup has no Windows counterpart. Windows has no process
// groups, and a job object cannot be armed from here: os/exec publishes
// cmd.Process only inside Cmd.Start, so a watcher goroutine that waits for it
// reads that field concurrently with the write. The native CI runs the Go
// tests with -race on Windows, and the race detector reports exactly that.
//
// The cleanup runs from the cancellation callback installed by the caller
// instead. os/exec creates the goroutine that calls that callback inside
// Cmd.Start, after cmd.Process is published, so reading the process there is
// ordered and the direct child and its descendants are known with certainty.
func configureProcessGroup(cmd *exec.Cmd) {}

// killProcessGroup terminates the CLI and every process it spawned.
//
// The CLI is killed first, so it cannot create new children while the tree is
// collected. Windows keeps the creator PID in the process entry even after
// the creator is gone, so the descendants are still reachable afterwards.
//
// Temporário no host: a morte de descendentes pertence ao IAPro-SDK
// (providers/process), que já a oferece para turnos de modelo com
// process.Options{ProcessGroup: true}. Este caminho cobre o comando que não
// é turno (codex login status): Proposta 4 em
// DEV/SDK_PATCH_PROPOSALS.md. Ver DEV/REGRAS_SDK_NEXUS.md.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	root := uint32(cmd.Process.Pid)
	_ = cmd.Process.Kill()
	killDescendants(root)
}

// killDescendants terminates every process below root, deepest first. A
// process that detached itself from the tree is out of reach, exactly as it
// is for a POSIX process group.
func killDescendants(root uint32) {
	children := processChildren()
	order := descendantsOf(root, children)
	for i := len(order) - 1; i >= 0; i-- {
		terminateProcess(order[i])
	}
}

// processChildren maps every process to the processes it created.
func processChildren() map[uint32][]uint32 {
	children := map[uint32][]uint32{}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return children
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ProcessID == entry.ParentProcessID {
			continue
		}
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], entry.ProcessID)
	}
	return children
}

// descendantsOf returns the descendants of root, parents before children.
func descendantsOf(root uint32, children map[uint32][]uint32) []uint32 {
	var order []uint32
	seen := map[uint32]bool{root: true}
	queue := []uint32{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for _, child := range children[pid] {
			if seen[child] {
				continue
			}
			seen[child] = true
			order = append(order, child)
			queue = append(queue, child)
		}
	}
	return order
}

// terminateProcess kills a single process, ignoring the errors of a process
// that is already gone.
func terminateProcess(pid uint32) {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(handle)
	_ = windows.TerminateProcess(handle, 1)
}

//go:build windows

package harness

import (
	"os/exec"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// childNamed returns the process ID of a child of parent whose executable is
// name, or 0. Filtering by name avoids observing a transient helper process.
func childNamed(parent uint32, name string) uint32 {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID != parent || entry.ProcessID == parent {
			continue
		}
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), name) {
			return entry.ProcessID
		}
	}
	return 0
}

// TestWindowsJobKillsDescendants proves the Windows equivalent of the POSIX
// process group: canceling a CLI takes the processes it spawned down with it.
// The fake Codex CLI is a shell script, so the test drives cmd.exe instead.
func TestWindowsJobKillsDescendants(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "ping -n 30 127.0.0.1")
	configureProcessGroup(cmd)
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() {
		killProcessGroup(cmd)
		_ = cmd.Wait()
	})
	if !waitProcessGroup(cmd, 15*time.Second) {
		t.Fatal("the CLI was not assigned to its job object")
	}
	if cmd.Process == nil {
		t.Fatal("the CLI did not start")
	}
	parent := uint32(cmd.Process.Pid)

	var child uint32
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && child == 0 {
		child = childNamed(parent, "PING.EXE")
		if child == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if child == 0 {
		t.Fatal("the CLI did not spawn a child to observe")
	}

	killProcessGroup(cmd)
	_ = cmd.Wait()

	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if processGone(int(child)) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the descendant process %d survived the canceled turn", child)
}

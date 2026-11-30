//go:build windows

package harness

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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

// cmdExecutable returns the command interpreter that spawns the descendant.
// COMSPEC is the canonical location on Windows; the PATH lookup covers images
// that do not export it.
func cmdExecutable(t *testing.T) string {
	t.Helper()
	if comspec := os.Getenv("COMSPEC"); comspec != "" {
		if _, err := os.Stat(comspec); err == nil {
			return comspec
		}
	}
	if path, err := exec.LookPath("cmd.exe"); err == nil {
		return path
	}
	t.Skip("cmd.exe is not available on this host")
	return ""
}

// descendantCommand returns the arguments that make the interpreter spawn a
// long-lived child, plus the executable name expected for that child. ping is
// the cheapest option and PowerShell covers images without ping. The test
// skips only when the host offers neither, because then there is no
// descendant to observe and nothing to prove.
func descendantCommand(t *testing.T) ([]string, string) {
	t.Helper()
	if path, err := exec.LookPath("ping.exe"); err == nil {
		// The base name keeps the command line free of quotes, so cmd.exe
		// never has to strip them.
		return []string{"/c", filepath.Base(path), "-n", "30", "127.0.0.1"}, "PING.EXE"
	}
	if path, err := exec.LookPath("powershell.exe"); err == nil {
		return []string{"/c", filepath.Base(path), "-NoProfile", "-Command", "Start-Sleep -Seconds 30"}, "POWERSHELL.EXE"
	}
	t.Skip("neither ping.exe nor powershell.exe is available to create an observable descendant")
	return nil, ""
}

// TestWindowsCancellationKillsDescendants proves the Windows equivalent of the
// POSIX process group: canceling a CLI takes the processes it spawned down
// with it. The fake Codex CLI is a shell script, so the test drives cmd.exe
// instead.
//
// The command is built with exec.CommandContext because os/exec refuses to
// start a command with a non-nil Cancel that did not come from a context, and
// the cancellation goes through the same path production uses:
// ctx -> cmd.Cancel -> killProcessGroup -> kill the tree.
func TestWindowsCancellationKillsDescendants(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args, childName := descendantCommand(t)
	cmd := exec.CommandContext(ctx, cmdExecutable(t), args...)
	configureProcessGroup(cmd)
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	waitDone := make(chan struct{})
	var waitMu sync.Mutex
	var waitErr error
	go func() {
		err := cmd.Wait()
		waitMu.Lock()
		waitErr = err
		waitMu.Unlock()
		close(waitDone)
	}()
	// waitError reads the exit error without racing the goroutine above.
	waitError := func() error {
		waitMu.Lock()
		defer waitMu.Unlock()
		return waitErr
	}
	t.Cleanup(func() {
		cancel()
		killProcessGroup(cmd)
		select {
		case <-waitDone:
		case <-time.After(10 * time.Second):
		}
	})

	if cmd.Process == nil {
		t.Fatal("the CLI did not start")
	}
	parent := uint32(cmd.Process.Pid)

	var child uint32
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && child == 0 {
		child = childNamed(parent, childName)
		if child == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if child == 0 {
		t.Fatalf("the CLI did not spawn a %s child to observe", childName)
	}

	// Canceling the context is the production path: os/exec calls cmd.Cancel,
	// which kills the CLI and every process below it.
	cancel()

	select {
	case <-waitDone:
	case <-time.After(15 * time.Second):
		t.Fatalf("the canceled CLI did not exit (wait error: %v)", waitError())
	}

	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if processGone(int(child)) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the descendant process %d survived the canceled turn", child)
}

// TestWindowsDirectChildKillLeavesDescendant is the negative control of
// TestWindowsCancellationKillsDescendants. Killing only the CLI leaves the
// process it spawned running, so the descendant assertion of the main test is
// not vacuous.
func TestWindowsDirectChildKillLeavesDescendant(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args, childName := descendantCommand(t)
	cmd := exec.CommandContext(ctx, cmdExecutable(t), args...)
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return nil
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}

	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-waitDone:
		case <-time.After(10 * time.Second):
		}
	})

	if cmd.Process == nil {
		t.Fatal("the CLI did not start")
	}
	parent := uint32(cmd.Process.Pid)

	var child uint32
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && child == 0 {
		child = childNamed(parent, childName)
		if child == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if child == 0 {
		t.Fatalf("the CLI did not spawn a %s child to observe", childName)
	}
	t.Cleanup(func() { terminateProcess(child) })

	cancel()
	select {
	case <-waitDone:
	case <-time.After(15 * time.Second):
		t.Fatal("the canceled CLI did not exit")
	}

	// The descendant must outlive the direct child: otherwise the control
	// would not prove that the cleanup really reaches the whole tree.
	time.Sleep(500 * time.Millisecond)
	if processGone(int(child)) {
		t.Fatalf("the descendant %d died with the direct child; the control proves nothing", child)
	}
}

//go:build windows

package harness

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// windowsJobs maps an in-flight CLI process to the job object that owns it. A
// process assigned to a job passes the job to every child it creates, so one
// TerminateJobObject call kills the whole tree. This is the Windows equivalent
// of the POSIX process group used by process_group_unix.go.
var windowsJobs sync.Map // map[*exec.Cmd]*processJob

type processJob struct {
	job      windows.Handle
	assigned chan struct{}
	once     sync.Once

	mu       sync.Mutex
	canceled bool
	closed   bool
}

// configureProcessGroup starts the CLI suspended and assigns it to a job object.
// Starting suspended removes the race between CreateProcess and the assignment:
// the CLI cannot spawn a child before it belongs to the job. A watcher resumes
// the process after the assignment succeeds.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		// Keep the turn runnable: cancellation then kills only the direct child.
		return
	}
	pj := &processJob{job: job, assigned: make(chan struct{})}
	windowsJobs.Store(cmd, pj)
	go pj.watch(cmd)
}

// killProcessGroup terminates the job, which kills the CLI and every process it
// spawned. It also kills the direct child, covering a cancellation that arrives
// before the assignment finishes.
func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if v, ok := windowsJobs.Load(cmd); ok {
		v.(*processJob).terminate()
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// waitProcessGroup reports whether the assignment attempt finished. Tests use it
// to look for descendants only after the CLI was resumed.
func waitProcessGroup(cmd *exec.Cmd, timeout time.Duration) bool {
	v, ok := windowsJobs.Load(cmd)
	if !ok {
		return false
	}
	select {
	case <-v.(*processJob).assigned:
		return true
	case <-time.After(timeout):
		return false
	}
}

// watch assigns the started process to the job and then resumes it. A failed
// assignment kills the suspended process instead of leaving it hanging.
func (j *processJob) watch(cmd *exec.Cmd) {
	defer windowsJobs.Delete(cmd)
	// Cmd.Start publishes the process; a failed launch never does.
	deadline := time.Now().Add(2 * time.Minute)
	for cmd.Process == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if cmd.Process == nil {
		j.close()
		return
	}
	pid := uint32(cmd.Process.Pid)
	proc, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		_ = cmd.Process.Kill()
		j.close()
		return
	}
	defer windows.CloseHandle(proc)

	j.mu.Lock()
	canceled := j.canceled
	j.mu.Unlock()
	if !canceled {
		if err := windows.AssignProcessToJobObject(j.job, proc); err != nil {
			_ = cmd.Process.Kill()
			j.close()
			return
		}
	}
	if canceled {
		j.terminate()
		_ = cmd.Process.Kill()
		j.close()
		return
	}
	resumeProcess(pid)
	j.settle()
	_, _ = windows.WaitForSingleObject(proc, windows.INFINITE)
	j.close()
}

// terminate marks the job canceled and kills every process assigned to it. It is
// safe to call before the assignment: the watcher terminates the job again once
// the process belongs to it. The handle stays valid until close, which runs only
// after the direct child exits.
func (j *processJob) terminate() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return
	}
	j.canceled = true
	if j.job != 0 {
		_ = windows.TerminateJobObject(j.job, 1)
	}
}

func (j *processJob) settle() { j.once.Do(func() { close(j.assigned) }) }

func (j *processJob) close() {
	j.mu.Lock()
	if j.closed {
		j.mu.Unlock()
		return
	}
	j.closed = true
	job := j.job
	j.job = 0
	j.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
	j.settle()
}

// resumeProcess resumes every thread of the process created with
// CREATE_SUSPENDED. A freshly created process has only its primary thread.
func resumeProcess(pid uint32) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			continue
		}
		_, _ = windows.ResumeThread(thread)
		windows.CloseHandle(thread)
	}
}

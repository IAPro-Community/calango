//go:build windows

package harness

import "golang.org/x/sys/windows"

// stillActive is STILL_ACTIVE from the Windows API: a process handle whose exit
// code is still this value belongs to a running process.
const stillActive = 259

// processGone reports whether the process no longer runs.
func processGone(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return true
	}
	defer windows.CloseHandle(handle)
	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return true
	}
	return code != stillActive
}

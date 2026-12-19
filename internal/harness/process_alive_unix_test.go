//go:build !windows

package harness

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
)

// processGone reports whether the process no longer runs. A zombie is already
// dead: it only waits for the init process to reap it.
func processGone(pid int) bool {
	if runtime.GOOS == "linux" {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return true
		}
		if idx := bytes.LastIndexByte(raw, ')'); idx >= 0 {
			fields := strings.Fields(string(raw[idx+1:]))
			if len(fields) > 0 && fields[0] == "Z" {
				return true
			}
		}
		return false
	}
	err := syscall.Kill(pid, 0)
	return errors.Is(err, syscall.ESRCH)
}

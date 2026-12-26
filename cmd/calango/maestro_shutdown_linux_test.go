package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMaestroShutdownDaemonFixture(t *testing.T) {
	if os.Getenv("CALANGO_MAESTRO_SHUTDOWN_FIXTURE") == "1" {
		os.Args = []string{"calango"} // only a bare call starts the daemon
		main()
		os.Exit(0)
	}
}

func maestroChildRunning(pid int) (bool, error) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	end := bytes.LastIndexByte(raw, ')')
	if end < 0 || len(raw) <= end+2 {
		return false, fmt.Errorf("invalid process stat for owned child %d", pid)
	}
	return raw[end+2] != 'Z' && raw[end+2] != 'X', nil
}

func TestDaemonShutdownReapsMaestroRegistryDescendant(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.Mkdir(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Never query the registry: an owned synthetic npm view blocks behind a
	// real descendant, making cancellation observable without timed startup.
	script := "#!/bin/sh\n[ \"$1\" = \"view\" ] || exit 64\nsleep 60 &\nprintf '%s\\n' \"$!\" > \"$HOME/owned-child.pid\"\nwait\n"
	if err := os.WriteFile(filepath.Join(binDir, "npm"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestMaestroShutdownDaemonFixture$")
	cmd.Env = []string{
		"CALANGO_MAESTRO_SHUTDOWN_FIXTURE=1", "PATH=" + binDir + ":/usr/bin:/bin",
		"HOME=" + filepath.Join(root, "home"), "XDG_CONFIG_HOME=" + filepath.Join(root, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(root, "cache"), "XDG_DATA_HOME=" + filepath.Join(root, "xdg"),
		"CALANGO_DATA_DIR=" + filepath.Join(root, "profile"), "CALANGO_ADDR=" + address,
		"CALANGO_VAULT_KEY=" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x66}, 32)),
	}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			_ = cmd.Process.Kill()
			<-done
		}
	})
	var pid int
	t.Cleanup(func() {
		if pid > 1 {
			if alive, _ := maestroChildRunning(pid); alive {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.Now().Add(10 * time.Second)
	for {
		select {
		case <-done:
			t.Fatalf("daemon exited before readiness: %v", waitErr)
		default:
		}
		raw, err := os.ReadFile(filepath.Join(root, "profile", "maestro", "owned-child.pid"))
		if err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		}
		if pid > 1 {
			alive, err := maestroChildRunning(pid)
			if err != nil {
				t.Fatal(err)
			}
			if alive {
				response, err := client.Get("http://" + address + "/healthz")
				if err == nil {
					_ = response.Body.Close()
					if response.StatusCode == http.StatusOK {
						break
					}
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("daemon and registry descendant never became ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		if waitErr != nil {
			t.Fatalf("SIGTERM shutdown failed: %v", waitErr)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("daemon did not finish normal shutdown")
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		alive, err := maestroChildRunning(pid)
		if err != nil {
			t.Fatal(err)
		}
		if !alive {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("owned Maestro registry descendant %d survived normal daemon exit", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

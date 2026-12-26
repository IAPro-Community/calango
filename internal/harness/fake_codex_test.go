package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The fake Codex CLI is this test binary itself. fakeCodex places a copy of it named
// codex (codex.exe on Windows) in an isolated directory; TestMain recognizes the name
// and runs fakeCodexMain instead of the tests. Being a Go program, the same fake runs
// on Linux, macOS and Windows, which a shell script could not.

// fakeChildEnv makes the fake start as the long-lived descendant of FAKE_CHILD.
const fakeChildEnv = "CALANGO_FAKE_CODEX_CHILD"

func TestMain(m *testing.M) {
	if os.Getenv(fakeChildEnv) == "1" {
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if name == "codex" {
		os.Exit(fakeCodexMain(os.Args[1:]))
	}
	if name == "claude" {
		os.Exit(fakeClaudeMain(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeCodexMain behaves like the codex CLI for the subcommands the harness uses. Its
// behaviour is driven by marker files next to the binary, not inherited environment
// variables, and it records its argv, stdin and environment there.
func fakeCodexMain(args []string) int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	dir := filepath.Dir(self)
	has := func(marker string) bool {
		_, err := os.Stat(filepath.Join(dir, marker))
		return err == nil
	}
	write := func(file, content string) {
		_ = os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600)
	}
	waitForChild := func() bool {
		child := exec.Command(self)
		child.Env = append(os.Environ(), fakeChildEnv+"=1")
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return false
		}
		write("child.pid", strconv.Itoa(child.Process.Pid))
		_ = child.Wait()
		return true
	}
	if len(args) == 0 {
		return 2
	}
	switch args[0] {
	case "login":
		write("login_home.txt", os.Getenv("CODEX_HOME"))
		if has("FAKE_LOGIN_CHILD") && !waitForChild() {
			return 2
		}
		if has("FAKE_SIGNED_OUT") {
			fmt.Println("Not logged in")
			return 1
		}
		if has("FAKE_BROKEN_LOGIN") {
			fmt.Println("Error checking login status: failed to deserialize CLI auth from file")
			return 1
		}
		if has("FAKE_API_KEY_LOGIN") {
			fmt.Println("API key configured - ***\nAuthentication is checked when you send a request.")
			return 0
		}
		fmt.Println("Logged in using ChatGPT")
		return 0
	case "exec":
		write("args.txt", strings.Join(args, "\n")+"\n")
		stdin, _ := io.ReadAll(os.Stdin)
		write("stdin.txt", string(stdin))
		write("home.txt", os.Getenv("CODEX_HOME"))
		write("mcp_token.txt", os.Getenv("CALANGO_MCP_TOKEN"))
		if has("FAKE_CHILD") && !waitForChild() {
			return 2
		}
		if has("FAKE_HANG") {
			time.Sleep(30 * time.Second)
		}
		if has("FAKE_AUTH_FAIL") {
			fmt.Println(`{"type":"thread.started","thread_id":"synthetic"}`)
			fmt.Println(`{"type":"turn.failed","error":{"message":"authentication required fixture-auth-secret"}}`)
			return 4
		}
		if has("FAKE_EXEC_FAIL") {
			fmt.Fprintln(os.Stderr, "boom with secret-prompt")
			return 3
		}
		if events, err := os.ReadFile(filepath.Join(dir, "events.jsonl")); err == nil {
			_, _ = os.Stdout.Write(events)
			if has("FAKE_EXIT_FAIL") {
				return 4
			}
			return 0
		}
		fmt.Println(`{"type":"thread.started","thread_id":"synthetic"}`)
		fmt.Println(`{"type":"item.completed","item":{"id":"message-1","type":"agent_message","text":"hello from fake codex"}}`)
		if has("FAKE_PARTIAL") {
			fmt.Fprintln(os.Stderr, "secret diagnostic")
			return 3
		}
		if has("FAKE_NO_USAGE") {
			fmt.Println(`{"type":"turn.completed"}`)
		} else {
			fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":7,"output_tokens":3}}`)
		}
		if has("FAKE_AUTH_EXIT_FAIL") {
			fmt.Fprintln(os.Stderr, "authentication required fixture-auth-secret")
			return 4
		}
		return 0
	case "app-server":
		if has("FAKE_RPC_CHILD") && waitForChild() {
			return 0
		}
		return 2
	}
	return 2
}

// fakeCodex places the fake CLI in a fresh directory and returns its path and that
// directory, where the markers go and the recordings appear.
func fakeCodex(t *testing.T) (bin, dir string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// TempDir would fail the whole test when Windows cannot unlink the binary it just
	// executed: an image that is still mapped stays locked for a moment. The directory
	// lives in the system temp root and the cleanup is best effort.
	dir, err = os.MkdirTemp("", "calango-fake-codex-")
	if err != nil {
		t.Fatalf("temp dir for the fake CLI: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	bin = filepath.Join(dir, "codex")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	// On Windows the copy is what breaks TempDir cleanup: an image that is still
	// mapped stays locked for a moment and the unlink fails with "Access is denied",
	// which fails the whole test in the t.Cleanup of TempDir. A link does not have the
	// problem, but only inside one filesystem; across devices the copy is the only
	// option, and the test falls back to it.
	if err := os.Link(self, bin); err == nil {
		return bin, dir
	}
	src, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(bin, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	return bin, dir
}

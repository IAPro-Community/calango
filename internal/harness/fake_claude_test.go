package harness

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeClaudeMain behaves like the claude CLI for the single-shot stream-json
// turn the harness uses. Behaviour is driven by marker files next to the
// binary; argv, stdin and the isolated environment are recorded there.
func fakeClaudeMain(args []string) int {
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
	write("args.txt", strings.Join(args, "\n")+"\n")
	stdin, _ := io.ReadAll(os.Stdin)
	write("stdin.txt", string(stdin))
	write("home.txt", os.Getenv("HOME"))
	write("config_dir.txt", os.Getenv("CLAUDE_CONFIG_DIR"))
	cwd, _ := os.Getwd()
	write("cwd.txt", cwd)
	write("mcp_token.txt", os.Getenv("CALANGO_MCP_TOKEN"))
	write("artifact.txt", os.Getenv("CLAUDE_CODE_DISABLE_ARTIFACT"))
	if has("FAKE_CHILD") {
		child := exec.Command(self)
		// A long-lived descendant: TestMain sleeps when this env var is set.
		child.Env = append(os.Environ(), fakeChildEnv+"=1")
		if err := child.Start(); err != nil {
			return 2
		}
		write("child.pid", fmt.Sprint(child.Process.Pid))
		_ = child.Wait()
	}
	// Record a copy of any --mcp-config file before the harness removes it.
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--mcp-config" {
			if raw, err := os.ReadFile(args[i+1]); err == nil {
				write("mcp_config.json", string(raw))
				if info, err := os.Stat(args[i+1]); err == nil {
					write("mcp_config_mode.txt", fmt.Sprintf("%o", info.Mode().Perm()))
				}
			}
		}
	}
	if has("FAKE_HANG") {
		time.Sleep(30 * time.Second)
	}
	if has("FAKE_EXEC_FAIL") {
		fmt.Fprintln(os.Stderr, "boom with secret-prompt")
		return 3
	}
	const session = "synthetic"
	// Like the real CLI, init declares the tools and MCP servers of the session.
	tools, servers := `[]`, `[]`
	if has("mcp_config.json") {
		tools, servers = `["mcp__calango__search"]`, `[{"name":"calango","status":"connected"}]`
	}
	switch {
	case has("FAKE_NATIVE_TOOL"):
		tools = `["Bash"]`
	case has("FAKE_OTHER_SERVER"):
		servers = `[{"name":"claude-artifacts","status":"connected"}]`
	}
	// Emit the auth diagnostic before init so a rejecting tool guard cannot
	// terminate the child before the competing diagnostic reaches stderr.
	if has("FAKE_AUTH_FAIL") {
		fmt.Fprintln(os.Stderr, "authentication required fixture-auth-secret")
	}
	if has("FAKE_NO_TOOL_LIST") {
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q}`+"\n", session)
	} else {
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"tools":%s,"mcp_servers":%s}`+"\n", session, tools, servers)
	}
	if has("FAKE_AUTH_FAIL") {
		return 4
	}
	fmt.Printf(`{"type":"assistant","session_id":%q,"uuid":"m1","parent_tool_use_id":null,"message":{"content":[{"type":"text","text":"hello from fake claude"}]}}`+"\n", session)
	if has("FAKE_UNSUPPORTED_MODEL") {
		fmt.Printf(`{"type":"result","subtype":"error_during_execution","session_id":%q,"is_error":true,"errors":["model not supported"]}`+"\n", session)
		return 1
	}
	if has("FAKE_NO_USAGE") {
		fmt.Printf(`{"type":"result","subtype":"success","session_id":%q,"is_error":false,"result":"hello from fake claude"}`+"\n", session)
		return 0
	}
	fmt.Printf(`{"type":"result","subtype":"success","session_id":%q,"is_error":false,"result":"hello from fake claude","usage":{"input_tokens":1,"output_tokens":1},"modelUsage":{"a":{"inputTokens":10,"outputTokens":2,"cacheReadInputTokens":3,"cacheCreationInputTokens":4},"b":{"inputTokens":5,"outputTokens":6,"cacheReadInputTokens":0,"cacheCreationInputTokens":0}}}`+"\n", session)
	if has("FAKE_AUTH_EXIT_FAIL") {
		fmt.Fprintln(os.Stderr, "authentication required fixture-auth-secret")
		return 4
	}
	if has("FAKE_EXIT_FAIL") {
		return 4
	}
	return 0
}

// fakeClaude places a fake claude binary in a fresh directory and returns its
// path and that directory, where markers go and recordings appear.
func fakeClaude(t *testing.T) (bin, dir string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir, err = os.MkdirTemp("", "calango-fake-claude-")
	if err != nil {
		t.Fatalf("temp dir for the fake CLI: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	bin = filepath.Join(dir, "claude")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err := os.Link(self, bin); err == nil {
		return bin, dir
	}
	raw, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, raw, 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, dir
}

// writeClaudeCredentials writes a local credential hint into an isolated home
// so Available reports the account as signed in.
func writeClaudeCredentials(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"claudeAiOauth":{"accessToken":"test-token","refreshToken":"test-refresh"}}`
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newFakeClaude returns a harness bound to an isolated, signed-in home and the
// fake binary's marker directory.
func newFakeClaude(t *testing.T) (*Claude, string) {
	t.Helper()
	bin, dir := fakeClaude(t)
	home := t.TempDir()
	writeClaudeCredentials(t, home)
	c, err := NewClaude(bin, t.TempDir(), home)
	if err != nil {
		t.Fatal(err)
	}
	return c, dir
}

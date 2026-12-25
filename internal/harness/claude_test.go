package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"calango/internal/gateway"
)

func claudeRequest(prompt string) gateway.Request {
	return gateway.Request{Provider: ClaudeName, Model: "claude-test", Prompt: prompt, MaxOutputTokens: 100}
}

func TestClaudeStreamsMessageAndMeasuredUsageFromFreshRun(t *testing.T) {
	c, dir := newFakeClaude(t)
	home := c.home

	var got []string
	usage, err := c.Complete(context.Background(), claudeRequest("say hi"), func(ch gateway.Chunk) {
		got = append(got, ch.Text)
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if len(got) != 1 || got[0] != "hello from fake claude" {
		t.Fatalf("streamed chunks = %q, want one final message", got)
	}
	if usage.Estimated || usage.TokensIn != 22 || usage.TokensOut != 8 {
		t.Fatalf("usage = %+v, want measured whole-tree tokens 22/8", usage)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	argList := strings.Split(strings.TrimSpace(string(args)), "\n")
	joined := strings.Join(argList, " ")
	if argList[0] != "-p" || !strings.Contains(joined, "--output-format stream-json") || !strings.Contains(joined, "--model claude-test") {
		t.Fatalf("args = %q", argList)
	}
	if strings.Contains(joined, "--resume") || strings.Contains(joined, "--continue") {
		t.Fatalf("fresh run must not resume or continue a session: %q", argList)
	}
	stdin, _ := os.ReadFile(filepath.Join(dir, "stdin.txt"))
	if string(stdin) != "say hi" {
		t.Fatalf("stdin = %q", stdin)
	}
	gotHome, _ := os.ReadFile(filepath.Join(dir, "home.txt"))
	gotDir, _ := os.ReadFile(filepath.Join(dir, "config_dir.txt"))
	if string(gotHome) != home || string(gotDir) != filepath.Join(home, ".claude") {
		t.Fatalf("home=%q config_dir=%q, want isolated account home", gotHome, gotDir)
	}
}

func TestClaudeKeepsMCPTokenOutOfArgvInPrivateConfigFile(t *testing.T) {
	c, dir := newFakeClaude(t)
	req := claudeRequest("hi")
	req.Tools = &gateway.ToolEndpoint{URL: "http://127.0.0.1:9/mcp/turn", Token: "turn-secret-token"}

	if _, err := c.Complete(context.Background(), req, nil); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args.txt"))
	if strings.Contains(string(args), "turn-secret-token") {
		t.Fatalf("token leaked into argv: %s", args)
	}
	if !strings.Contains(string(args), "--strict-mcp-config") || !strings.Contains(string(args), "--mcp-config") {
		t.Fatalf("args = %s", args)
	}
	cfg, err := os.ReadFile(filepath.Join(dir, "mcp_config.json"))
	if err != nil {
		t.Fatalf("mcp config was not recorded: %v", err)
	}
	if !strings.Contains(string(cfg), `"url":"http://127.0.0.1:9/mcp/turn"`) ||
		!strings.Contains(string(cfg), `"Authorization":"Bearer turn-secret-token"`) {
		t.Fatalf("mcp config = %s", cfg)
	}
	if runtime.GOOS != "windows" {
		mode, _ := os.ReadFile(filepath.Join(dir, "mcp_config_mode.txt"))
		if strings.TrimSpace(string(mode)) != "600" {
			t.Fatalf("mcp config mode = %q, want 600", strings.TrimSpace(string(mode)))
		}
	}
	if tok, _ := os.ReadFile(filepath.Join(dir, "mcp_token.txt")); string(tok) != "turn-secret-token" {
		t.Fatalf("CALANGO_MCP_TOKEN env = %q", tok)
	}
	// The harness removes the temporary config once the turn ends.
	argList := strings.Split(strings.TrimSpace(string(args)), "\n")
	for i, a := range argList {
		if a == "--mcp-config" && i+1 < len(argList) {
			if _, err := os.Stat(argList[i+1]); !os.IsNotExist(err) {
				t.Fatalf("temporary mcp config still exists at %s: %v", argList[i+1], err)
			}
		}
	}
}

func TestClaudeSignedOutFailsBeforeRunningExec(t *testing.T) {
	bin, dir := fakeClaude(t)
	c, err := NewClaude(bin, t.TempDir(), t.TempDir()) // isolated home without credentials
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Complete(context.Background(), claudeRequest("hi"), nil)
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v, want ErrSignedOut", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "args.txt")); statErr == nil {
		t.Fatal("claude exec ran while signed out")
	}
}

func TestClaudeNotInstalled(t *testing.T) {
	c, err := NewClaude(filepath.Join(t.TempDir(), "missing-claude"), t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Complete(context.Background(), claudeRequest("hi"), nil)
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("err = %v, want ErrNotInstalled", err)
	}
}

func TestNewClaudeRequiresWorkDir(t *testing.T) {
	if _, err := NewClaude("", "", ""); err == nil {
		t.Fatal("expected an error without a working directory")
	}
}

func TestClaudeExecFailureDoesNotEchoOutput(t *testing.T) {
	c, dir := newFakeClaude(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_EXEC_FAIL"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var chunks int
	_, err := c.Complete(context.Background(), claudeRequest("hi"), func(gateway.Chunk) { chunks++ })
	if err == nil {
		t.Fatal("expected an error from a failing claude exec")
	}
	if chunks != 0 {
		t.Fatalf("streamed %d chunks from a failed run", chunks)
	}
	if strings.Contains(err.Error(), "secret-prompt") {
		t.Fatalf("error echoes CLI output: %v", err)
	}
}

func TestClaudeMissingTerminalUsageIsEstimated(t *testing.T) {
	c, dir := newFakeClaude(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_NO_USAGE"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	usage, err := c.Complete(context.Background(), claudeRequest("say hi"), nil)
	if err != nil || !usage.Estimated || usage.TokensIn <= 0 || usage.TokensOut <= 0 {
		t.Fatalf("missing measured usage: %+v %v", usage, err)
	}
}

func TestClaudeCancellationStopsTheRun(t *testing.T) {
	c, dir := newFakeClaude(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_HANG"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.Complete(ctx, claudeRequest("hi"), nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("cancelled run took %s; the CLI was not stopped", elapsed)
	}
}

// flagValue returns the argument after flag in the recorded argv.
func flagValue(t *testing.T, dir, flag string) (string, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

func TestClaudeRunsInTheConfiguredWorkDir(t *testing.T) {
	c, dir := newFakeClaude(t)
	if _, err := c.Complete(context.Background(), claudeRequest("hi"), nil); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "cwd.txt"))
	if err != nil {
		t.Fatal(err)
	}
	gotInfo, err := os.Stat(string(got))
	if err != nil {
		t.Fatal(err)
	}
	wantInfo, err := os.Stat(c.workDir)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(gotInfo, wantInfo) {
		t.Fatalf("cwd = %q, want %q", got, c.workDir)
	}
}

// Native tools act without Calango's approval, so no turn may offer them. Settings are
// not loaded either, because their hooks and MCP servers would run outside the gateway.
func TestClaudeNeverOffersToolsOutsideTheApprovalGateway(t *testing.T) {
	for name, tools := range map[string]*gateway.ToolEndpoint{
		"text only": nil,
		"with mcp":  {URL: "http://127.0.0.1:9/mcp/turn", Token: "turn-secret-token"},
	} {
		t.Run(name, func(t *testing.T) {
			c, dir := newFakeClaude(t)
			req := claudeRequest("hi")
			req.Tools = tools
			if _, err := c.Complete(context.Background(), req, nil); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			if v, ok := flagValue(t, dir, "--tools"); !ok || v != "" {
				t.Fatalf("--tools = %q (present=%v), want an empty list", v, ok)
			}
			if v, ok := flagValue(t, dir, "--setting-sources"); !ok || v != "" {
				t.Fatalf("--setting-sources = %q (present=%v), want none", v, ok)
			}
			args, _ := os.ReadFile(filepath.Join(dir, "args.txt"))
			if !strings.Contains(string(args), "--strict-mcp-config") {
				t.Fatalf("ambient MCP servers are not excluded: %q", args)
			}
			allowed, ok := flagValue(t, dir, "--allowedTools")
			if tools == nil && ok {
				t.Fatalf("text-only turn allows tools: %q", allowed)
			}
			if tools != nil && allowed != "mcp__calango" {
				t.Fatalf("--allowedTools = %q, want only the turn gateway", allowed)
			}
		})
	}
}

// As flags pedem a restrição; o init mostra o que a sessão tem de fato. Se houver algo
// fora do gateway, ou se o CLI não declarar, o turno falha sem entregar texto.
func TestClaudeRefusesASessionWithToolsOutsideTheGateway(t *testing.T) {
	for _, marker := range []string{"FAKE_NATIVE_TOOL", "FAKE_OTHER_SERVER", "FAKE_NO_TOOL_LIST"} {
		for _, withMCP := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s mcp=%v", marker, withMCP), func(t *testing.T) {
				c, dir := newFakeClaude(t)
				if err := os.WriteFile(filepath.Join(dir, marker), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				req := claudeRequest("hi")
				if withMCP {
					req.Tools = &gateway.ToolEndpoint{URL: "http://127.0.0.1:9/mcp/turn", Token: "turn-token"}
				}
				streamed := 0
				_, err := c.Complete(context.Background(), req, func(gateway.Chunk) { streamed++ })
				if !errors.Is(err, ErrUnexpectedTools) || streamed != 0 {
					t.Fatalf("err=%v streamed=%d, want ErrUnexpectedTools and no text", err, streamed)
				}
			})
		}
	}
}

func TestClaudeTurnsArtifactsOffAndDeniesWhatWasNotPreapproved(t *testing.T) {
	c, dir := newFakeClaude(t)
	if _, err := c.Complete(context.Background(), claudeRequest("hi"), nil); err != nil {
		t.Fatal(err)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args.txt"))
	if !strings.Contains(string(args), "--permission-mode\ndontAsk\n") {
		t.Fatalf("args = %q", args)
	}
	if off, _ := os.ReadFile(filepath.Join(dir, "artifact.txt")); string(off) != "1" {
		t.Fatalf("CLAUDE_CODE_DISABLE_ARTIFACT = %q, want 1", off)
	}
}

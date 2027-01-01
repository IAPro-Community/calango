package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"calango/internal/core"
	"calango/internal/gateway"

	"github.com/IAPro-Community/IAPro-SDK/model"
	"github.com/IAPro-Community/IAPro-SDK/providers"
	sdkclaude "github.com/IAPro-Community/IAPro-SDK/providers/claude"
	claudeparser "github.com/IAPro-Community/IAPro-SDK/providers/parsers/claude"
	"github.com/IAPro-Community/IAPro-SDK/providers/process"
	sdkruntime "github.com/IAPro-Community/IAPro-SDK/runtime"
)

// ClaudeName is the gateway provider name of the Claude Code CLI harness.
const ClaudeName = core.ProviderKindClaude

// Claude runs turns through the Anthropic Claude Code CLI (`claude -p`). It
// implements gateway.Provider. Each turn is a fresh single-shot process; the
// account home isolates the CLI configuration (CLAUDE_CONFIG_DIR/HOME) from the
// person's default login. MCP calls remain subject to Calango's turn gateway.
type Claude struct {
	bin     string
	workDir string
	// home is the isolated HOME of this account; empty uses the person's
	// default Claude configuration.
	home string
}

// NewClaude returns a Claude harness. bin is the CLI binary ("claude" when
// empty). workDir is the working root for every run; it must already exist.
// home is the isolated HOME for this account; empty uses the default home.
func NewClaude(bin, workDir, home string) (*Claude, error) {
	if workDir == "" {
		return nil, errors.New("harness: claude working directory is required")
	}
	if bin == "" {
		bin = "claude"
	}
	return &Claude{bin: bin, workDir: workDir, home: home}, nil
}

// Name implements gateway.Provider.
func (c *Claude) Name() string { return ClaudeName }

// MayHaveSideEffects includes native tools even without an MCP endpoint.
func (c *Claude) MayHaveSideEffects() bool { return true }

// Bin returns the CLI binary the harness runs.
func (c *Claude) Bin() string { return c.bin }

// Env returns the environment overrides for a read-only probe: the isolated
// account home, exactly like a model turn. It carries no token.
func (c *Claude) Env() []string {
	if c.home == "" {
		return nil
	}
	return []string{"HOME=" + c.home, "CLAUDE_CONFIG_DIR=" + filepath.Join(c.home, ".claude")}
}

func (c *Claude) launchWithHome(ctx context.Context, home string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Dir = c.workDir
	overrides := make(map[string]string)
	if home != "" {
		overrides["HOME"] = home
		overrides["CLAUDE_CONFIG_DIR"] = filepath.Join(home, ".claude")
	}
	// --strict-mcp-config still loads the built-in artifact publisher unless it is off, and
	// tool search would add a native tool next to the MCP ones.
	overrides["CLAUDE_CODE_DISABLE_ARTIFACT"] = "1"
	overrides["ENABLE_TOOL_SEARCH"] = "false"
	// Allow only platform variables; never inherit a previous turn's token.
	cmd.Env = sdkruntime.EnvSet(safeCLIEnv(os.Environ()), overrides, "CALANGO_MCP_TOKEN")
	return cmd
}

// credentialsDir is the CLAUDE_CONFIG_DIR of the account: the isolated home
// when set, otherwise the person's default ~/.claude.
func (c *Claude) credentialsDir() string {
	if c.home != "" {
		return filepath.Join(c.home, ".claude")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude")
}

// Available reports whether the CLI is installed and has a local sign-in for
// this account. The credential file is only local metadata: being present
// does not prove the remote session is still valid, so the turn itself can
// still fail with ErrAuthAfterDispatch.
func (c *Claude) Available(_ context.Context) (Status, error) {
	if _, err := sdkruntime.LookPath(c.bin); err != nil {
		return Status{}, nil
	}
	dir := c.credentialsDir()
	if dir == "" {
		return Status{Installed: true}, nil
	}
	for _, name := range []string{".credentials.json", "credentials.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		hints, ok := sdkclaude.ParseCredentialHints(raw)
		if !ok {
			continue
		}
		signedIn := hints.HasAccess || hints.HasRefresh
		if signedIn && hints.HasExpiry && !hints.HasRefresh && time.Now().After(hints.ExpiresAt) {
			signedIn = false
		}
		return Status{Installed: true, SignedIn: signedIn}, nil
	}
	return Status{Installed: true}, nil
}

// writeMCPConfig writes a private 0600 config carrying the turn's MCP endpoint
// and bearer token. The token never goes into argv or logs; the file is
// removed by the returned cleanup.
func writeMCPConfig(home string, tools *gateway.ToolEndpoint) (path string, cleanup func(), err error) {
	dir := os.TempDir()
	if home != "" {
		dir = filepath.Join(home, ".calango")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", nil, err
		}
	}
	f, err := os.CreateTemp(dir, "mcp-*.json")
	if err != nil {
		return "", nil, err
	}
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"calango": map[string]any{
				"type":    "http",
				"url":     tools.URL,
				"headers": map[string]string{"Authorization": "Bearer " + tools.Token},
			},
		},
	}
	enc, err := json.Marshal(cfg)
	if err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", nil, err
	}
	if err := f.Chmod(0o600); err != nil && os.PathSeparator != '\\' {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", nil, err
	}
	if _, err := f.Write(enc); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", nil, err
	}
	return f.Name(), func() { _ = os.Remove(f.Name()) }, nil
}

// Complete implements gateway.Provider. Each turn is a fresh single-shot
// Claude Code stream-json session (never --resume/--continue), so restored
// session usage is never attributed to a new run. The SDK decoder requires the
// terminal result event and measures whole-tree usage.
func (c *Claude) Complete(ctx context.Context, req gateway.Request, stream func(gateway.Chunk)) (gateway.Usage, error) {
	status, err := c.Available(ctx)
	if err != nil {
		return gateway.Usage{}, err
	}
	if !status.Installed {
		return gateway.Usage{}, fmt.Errorf("%w: %s", ErrNotInstalled, c.bin)
	}
	if !status.SignedIn {
		return gateway.Usage{}, ErrSignedOut
	}

	// mcpTokenEnv names the variable that carries a turn's MCP bearer token.
	const mcpTokenEnv = "CALANGO_MCP_TOKEN"
	// Native tools (shell, file edits, web) act without Calango's approval, so no turn
	// offers them: the only tools are the ones behind the turn gateway. Settings are not
	// loaded because their hooks, permissions and MCP servers would bypass it as well.
	args := []string{
		"-p", "--output-format", "stream-json", "--verbose", "--model", req.Model,
		"--tools", "",
		"--setting-sources", "",
		"--strict-mcp-config",
		"--permission-mode", "dontAsk",
	}
	var mcpConfigPath string
	if req.Tools != nil {
		path, cleanup, err := writeMCPConfig(c.home, req.Tools)
		if err != nil {
			return gateway.Usage{}, fmt.Errorf("harness: claude mcp config: %w", err)
		}
		defer cleanup()
		mcpConfigPath = path
		args = append(args, "--mcp-config", mcpConfigPath, "--allowedTools", "mcp__calango")
	}

	var textBytes int64
	var messages int
	guard := &toolGuard{mcp: req.Tools != nil}
	guard.Decoder = claudeparser.NewExecDecoder(func(event providers.Event) error {
		if event.Kind != providers.EventText {
			return nil
		}
		text := strings.TrimSpace(event.Text)
		if text == "" {
			return nil
		}
		if messages > 0 {
			text = "\n\n" + text
		}
		messages++
		textBytes += int64(len(text))
		if stream != nil {
			stream(gateway.Chunk{Text: text})
		}
		return nil
	})
	result, err := process.RunWithOptions(ctx, func(runCtx context.Context) (*exec.Cmd, error) {
		cmd := c.launchWithHome(runCtx, c.home, args...)
		if req.Tools != nil {
			cmd.Env = sdkruntime.EnvSet(cmd.Env, map[string]string{mcpTokenEnv: req.Tools.Token})
		}
		return cmd, nil
	}, req.Prompt, guard, process.Options{ProcessGroup: true})
	if guard.err != nil {
		return gateway.Usage{}, guard.err
	}
	// The SDK classifies the failure; the host only names the ones that are
	// safe to retry elsewhere. A model the account cannot use is a caller fix.
	if err != nil && result.Failure.Kind == model.FailureModelUnsupported {
		return gateway.Usage{}, errors.Join(ErrModelNotSupported, err)
	}
	err = postDispatchAuth(ctx, err, result.Failure.Kind)
	// A failed turn with complete measured usage must still be recorded. If
	// usage is missing on failure, return zero so gateway charges its reservation.
	if result.InputTokens != nil && result.OutputTokens != nil {
		usage := gateway.Usage{TokensIn: *result.InputTokens, TokensOut: *result.OutputTokens}
		if err != nil {
			return usage, fmt.Errorf("harness: claude exec failed: %w", err)
		}
		if messages == 0 {
			return usage, errors.New("harness: claude finished without a message")
		}
		return usage, nil
	}
	if err != nil {
		return gateway.Usage{}, fmt.Errorf("harness: claude exec failed: %w", err)
	}
	if messages == 0 {
		return gateway.Usage{}, errors.New("harness: claude finished without a message")
	}
	return gateway.Usage{
		TokensIn:  estimateTokens(req.Prompt),
		TokensOut: (textBytes + 3) / 4,
		Estimated: true,
	}, nil
}

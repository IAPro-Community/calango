// Package harness runs model turns through agent CLIs. A CLI is a model
// provider behind the gateway: Calango builds the prompt, the gateway checks
// and records the budget, and the CLI runs the turn in an isolated process.
package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"calango/internal/core"
	"calango/internal/gateway"

	"github.com/IAPro-Community/IAPro-SDK/model"
	"github.com/IAPro-Community/IAPro-SDK/providers"
	sdkcodex "github.com/IAPro-Community/IAPro-SDK/providers/codex"
	codexparser "github.com/IAPro-Community/IAPro-SDK/providers/parsers/codex"
	"github.com/IAPro-Community/IAPro-SDK/providers/process"
	sdkruntime "github.com/IAPro-Community/IAPro-SDK/runtime"
)

// ErrSignedOut means the CLI has no valid sign-in on this machine. The fix is
// to sign in again with the CLI, outside Calango.
var ErrSignedOut = errors.New("harness: CLI is signed out; sign in again with the CLI on this machine")

// ErrAuthAfterDispatch reports authentication failure during a model invocation.
// Unlike ErrSignedOut, it does not certify that the invocation never started:
// callers must not use it to retry another account or release an admission fence.
var ErrAuthAfterDispatch = errors.New("harness: CLI authentication failed during execution; sign in again with the CLI on this machine")

// postDispatchAuth uses the SDK classification without discarding the original
// error (or the measured usage handled by the caller). Cancellation, failures
// that certify no dispatch, and the Claude tool guard take precedence.
func postDispatchAuth(ctx context.Context, err error, kind model.FailureKind) error {
	if err == nil || kind != model.FailureAuth || ctx.Err() != nil ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, ErrQuotaNotDispatched) || errors.Is(err, ErrUnexpectedTools) {
		return err
	}
	return errors.Join(ErrAuthAfterDispatch, err)
}

// ErrNotInstalled means the CLI binary was not found on PATH.
var ErrNotInstalled = errors.New("harness: CLI is not installed or not on PATH")

// ErrModelNotSupported means the requested model is outside this login's
// catalog. The caller must choose another model; retrying cannot help.
var ErrModelNotSupported = errors.New("harness: the model is not supported by this login")

// ErrQuotaIdentityChanged is emitted only before a model dispatch.
var ErrQuotaIdentityChanged = errors.New("harness: quota identity changed before dispatch")

// ErrQuotaNotDispatched proves the model invocation was never started.
var ErrQuotaNotDispatched = process.ErrNotDispatched

// CodexName is the gateway provider name of the Codex CLI harness.
const CodexName = core.ProviderKindCodex

// Status says whether a CLI can run a turn right now.
type Status struct {
	Installed bool
	SignedIn  bool
}

// Codex runs turns through the OpenAI Codex CLI (`codex exec`). It implements
// gateway.Provider. Runs are isolated from the person's Codex configuration
// and session history; MCP calls remain subject to Calango's turn gateway.
type Codex struct {
	bin     string
	workDir string
	// home is the CODEX_HOME of this account. Empty means the person's default
	// Codex home, which is ADR 0013's shared default.
	home            string
	coordinateQuota bool
}

// NewCodex returns a Codex harness. bin is the CLI binary ("codex" when empty).
// workDir is the Codex working root for every run; it must already exist. home
// is the CODEX_HOME for this account; empty uses the default Codex home.
func NewCodex(bin, workDir, home string) (*Codex, error) {
	if workDir == "" {
		return nil, errors.New("harness: codex working directory is required")
	}
	if bin == "" {
		bin = "codex"
	}
	return &Codex{bin: bin, workDir: workDir, home: home}, nil
}

func (c *Codex) launchWithHome(ctx context.Context, home string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin, args...)
	overrides := make(map[string]string)
	if home != "" {
		overrides["CODEX_HOME"] = home
	}
	// Allow only platform variables; never inherit a previous turn's token.
	cmd.Env = sdkruntime.EnvSet(safeCLIEnv(os.Environ()), overrides, "CALANGO_MCP_TOKEN")
	return cmd
}

// CoordinateQuota serializes dedicated-home runs with quota maintenance.
func (c *Codex) CoordinateQuota() { c.coordinateQuota = true }

// Name implements gateway.Provider.
func (c *Codex) Name() string { return CodexName }

// MayHaveSideEffects includes native commands even without an MCP endpoint.
func (c *Codex) MayHaveSideEffects() bool { return true }

// Available reports whether the CLI is installed and signed in. It runs
// `codex login status`, which does not contact the model.
func (c *Codex) Available(ctx context.Context) (Status, error) {
	return c.available(ctx, c.home)
}

func (c *Codex) available(ctx context.Context, home string) (Status, error) {
	if _, err := exec.LookPath(c.bin); err != nil {
		return Status{}, nil
	}
	var cmd *exec.Cmd
	signedIn, err := sdkcodex.CheckLoginStatusWithOptions(ctx, func(runCtx context.Context) (*exec.Cmd, error) {
		cmd = c.launchWithHome(runCtx, home, "login", "status")
		return cmd, nil
	}, process.Options{ProcessGroup: true})
	// The SDK only knows "Logged in", and an API key login prints "API key configured".
	// Codex exits 0 only with a login. Temporary: DEV/SDK_PATCH_PROPOSALS.md, proposal 6.
	if errors.Is(err, sdkcodex.ErrProcess) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		signedIn, err = true, nil
	}
	if err != nil {
		return Status{Installed: true}, fmt.Errorf("harness: codex login status: %w", err)
	}
	return Status{Installed: true, SignedIn: signedIn}, nil
}

// Complete implements gateway.Provider. The SDK decodes JSONL assistant messages
// as they complete and uses measured terminal usage when available. Calango
// retains the launch policy, MCP endpoint, account home and budget authority.
func (c *Codex) Complete(ctx context.Context, req gateway.Request, stream func(gateway.Chunk)) (gateway.Usage, error) {
	home := c.home
	if req.CodexHome != "" {
		home = req.CodexHome
	}
	if c.coordinateQuota && home != "" {
		release, err := lockQuotaHome(ctx, home)
		if err != nil {
			return gateway.Usage{}, errors.Join(ErrQuotaNotDispatched, err)
		}
		defer release()
	}
	status, err := c.available(ctx, home)
	if err != nil {
		return gateway.Usage{}, errors.Join(ErrQuotaNotDispatched, err)
	}
	if !status.Installed {
		return gateway.Usage{}, fmt.Errorf("%w: %s", ErrNotInstalled, c.bin)
	}
	if !status.SignedIn {
		return gateway.Usage{}, ErrSignedOut
	}

	if req.AdmissionScope != nil {
		adapter := QuotaAdapter{Codex: c}
		current, err := adapter.Identity(req.AdmissionOwner, req.AdmissionScope.ProfileID)
		if err != nil || current.Scope != *req.AdmissionScope || req.CodexHome != "" || req.CheckAdmission == nil {
			return gateway.Usage{}, ErrQuotaIdentityChanged
		}
		if err := req.CheckAdmission(ctx); err != nil {
			return gateway.Usage{}, ErrQuotaIdentityChanged
		}
	} else if req.CapacityRoute != nil {
		return gateway.Usage{}, ErrQuotaIdentityChanged
	}

	// mcpTokenEnv names the variable that carries a turn's MCP bearer token.
	const mcpTokenEnv = "CALANGO_MCP_TOKEN"
	args := []string{
		"exec",
		"--json",
		"--ephemeral",
		"--ignore-user-config",
		"--ignore-rules",
		"--skip-git-repo-check",
		"--sandbox", "workspace-write",
		"-C", c.workDir,
		"-m", req.Model,
	}
	if req.Tools != nil {
		// The token travels in the environment; argv only names the variable.
		args = append(args,
			"-c", fmt.Sprintf("mcp_servers.calango.url=%q", req.Tools.URL),
			"-c", fmt.Sprintf("mcp_servers.calango.bearer_token_env_var=%q", mcpTokenEnv),
			// `codex exec` cannot ask a person, so it cancels every write tool it would ask
			// about. This hands the decision for this server alone to Calango's gateway,
			// which holds each connector write until the person approves it (ADR 0018).
			"-c", `mcp_servers.calango.default_tools_approval_mode="approve"`,
		)
	}
	args = append(args, "-")
	var textBytes int64
	var messages int
	result, err := process.RunWithOptions(ctx, func(runCtx context.Context) (*exec.Cmd, error) {
		cmd := c.launchWithHome(runCtx, home, args...)
		if req.Tools != nil {
			cmd.Env = sdkruntime.EnvSet(cmd.Env, map[string]string{mcpTokenEnv: req.Tools.Token})
		}
		return cmd, nil
	}, req.Prompt, codexparser.NewExecDecoder(func(event providers.Event) error {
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
	}), process.Options{ProcessGroup: true})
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
			return usage, fmt.Errorf("harness: codex exec failed: %w", err)
		}
		if messages == 0 {
			return usage, errors.New("harness: codex finished without a message")
		}
		return usage, nil
	}
	if err != nil {
		return gateway.Usage{}, fmt.Errorf("harness: codex exec failed: %w", err)
	}
	if messages == 0 {
		return gateway.Usage{}, errors.New("harness: codex finished without a message")
	}
	return gateway.Usage{
		TokensIn:  estimateTokens(req.Prompt),
		TokensOut: (textBytes + 3) / 4,
		Estimated: true,
	}, nil
}

// estimateTokens uses the gateway's rough four bytes per token.
func estimateTokens(s string) int64 {
	return (int64(len(s)) + 3) / 4
}

// Bin returns the CLI binary the harness runs.
func (c *Codex) Bin() string { return c.bin }

// Env returns the environment for a read-only probe: the process environment
// plus the account home, exactly like a model turn. It carries no token.
func (c *Codex) Env() []string {
	if c.home == "" {
		return nil
	}
	return []string{"CODEX_HOME=" + c.home}
}

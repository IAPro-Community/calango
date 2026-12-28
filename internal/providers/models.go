package providers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	sdkcodex "github.com/IAPro-Community/IAPro-SDK/providers/codex"
	codexparser "github.com/IAPro-Community/IAPro-SDK/providers/parsers/codex"
	sdkprocess "github.com/IAPro-Community/IAPro-SDK/providers/process"

	"calango/internal/core"
	"calango/internal/harness"
)

const (
	maxCatalogProbeBytes = 4 << 20
	catalogProbeTimeout  = 10 * time.Second
)

// Get returns one account owned by ownerID.
func (s *Service) Get(ctx context.Context, ownerID, id string) (View, error) {
	accounts, err := s.cfg.Repo.ListProviderAccounts(ctx, ownerID)
	if err != nil {
		return View{}, err
	}
	for _, a := range accounts {
		if a.ID == id {
			return s.view(a), nil
		}
	}
	return View{}, fmt.Errorf("%w: provider account %s", core.ErrNotFound, id)
}

// CodexModels lists the models the account's CLI can use. The catalog comes
// from the CLI itself (read-only probe), never from a table duplicated here.
// The probe runs with the account's isolated home and a filtered allowlist
// environment so daemon secrets (such as CALANGO_VAULT_KEY) never leak.
func (s *Service) CodexModels(ctx context.Context, ownerID, id string) ([]codexparser.Model, error) {
	view, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if view.Kind != core.ProviderKindCodex {
		return nil, nil
	}
	cli, err := harness.NewCodex(s.cfg.CodexBin, s.cfg.CodexWorkDir, s.codexHome(view.ProviderAccount))
	if err != nil {
		return nil, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, catalogProbeTimeout)
	defer cancel()
	env := append(harness.SafeCLIEnv(os.Environ()), cli.Env()...)
	launch := sdkcodex.LaunchCatalog(cli.Bin(), env, s.cfg.CodexWorkDir, sdkcodex.CatalogBundled)
	cmd, err := launch(probeCtx)
	if err != nil || cmd == nil {
		return nil, fmt.Errorf("%w: codex model catalog", core.ErrInvalidInput)
	}
	out, err := runProbe(cmd)
	if err != nil {
		return nil, fmt.Errorf("%w: codex model catalog", core.ErrInvalidInput)
	}
	models, err := sdkcodex.DecodeCatalog(out)
	if err != nil {
		return nil, fmt.Errorf("%w: codex model catalog", core.ErrInvalidInput)
	}
	return models, nil
}

type boundedProbeBuffer struct {
	buf      bytes.Buffer
	exceeded bool
}

func (b *boundedProbeBuffer) Write(p []byte) (int, error) {
	if len(p) > maxCatalogProbeBytes-b.buf.Len() {
		b.exceeded = true
		return 0, errors.New("probe output exceeds limit")
	}
	return b.buf.Write(p)
}

// runProbe runs a read-only probe inside a managed process group with bounded
// stdout. The error stays opaque because CLI output can echo paths or tokens.
func runProbe(cmd *exec.Cmd) ([]byte, error) {
	var stdout boundedProbeBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil
	cmd.WaitDelay = 2 * time.Second
	proc, err := sdkprocess.Start(cmd, sdkprocess.Options{ProcessGroup: true})
	if err != nil {
		return nil, err
	}
	waitErr := proc.Wait()
	if stdout.exceeded {
		return nil, errors.New("probe output limit exceeded")
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return nil, fmt.Errorf("probe exit %d", exitErr.ExitCode())
		}
		return nil, waitErr
	}
	return stdout.buf.Bytes(), nil
}

package providers

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunProbeBoundsOutputAndEnvAllowlist(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test")
	}
	t.Setenv("CALANGO_VAULT_KEY", "sentinel-secret-value")

	dir := t.TempDir()
	script := filepath.Join(dir, "fake-codex")
	body := "#!/bin/sh\nif [ -n \"$CALANGO_VAULT_KEY\" ]; then echo LEAK; exit 2; fi\nprintf '{\"models\":[]}\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), script)
	cmd.Env = append(os.Environ(), "CALANGO_VAULT_KEY=")
	if out, err := runProbe(cmd); err != nil || !strings.Contains(string(out), "models") {
		t.Fatalf("runProbe failed: (%q, %v)", string(out), err)
	}

	// Verify oversized output fails closed.
	big := exec.CommandContext(context.Background(), "sh", "-c", "dd if=/dev/zero bs=1048576 count=5 2>/dev/null")
	if _, err := runProbe(big); err == nil {
		t.Fatal("expected oversized probe output to fail")
	}
}

package providers

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"calango/internal/core"
)

func TestCLISetupPOSIX(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell assignment syntax")
	}
	shell := "/bin/sh"
	if _, err := os.Stat(shell); err != nil {
		t.Skip("POSIX shell unavailable")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{core.ProviderKindCodex, core.ProviderKindClaude} {
		fixture := "#!/bin/sh\nprintf '%s\\n' \"$CODEX_HOME\" \"$HOME\" \"$CLAUDE_CONFIG_DIR\" \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, kind), []byte(fixture), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, segment := range []string{"plain", "space path", "single'quote", "double\"quote", "dollar$MARKER", "all ' \" $MARKER"} {
		t.Run(segment, func(t *testing.T) {
			svc, _, _ := newClaudeService(t)
			svc.cfg.AccountsDir = filepath.Join(root, segment)
			for _, kind := range []string{core.ProviderKindCodex, core.ProviderKindClaude} {
				for _, label := range []string{core.DefaultAccountLabel, "work", "personal"} {
					view, err := svc.Create(context.Background(), "owner", kind, label)
					if err != nil {
						t.Fatal(err)
					}
					args := []string{"login"}
					want := []string{"default-codex", "default-home", "default-claude"}
					accountHome := filepath.Join(svc.cfg.AccountsDir, kind, label)
					if kind == core.ProviderKindClaude {
						args = []string{"auth", "login"}
						if label != core.DefaultAccountLabel {
							want[1], want[2] = accountHome, filepath.Join(accountHome, ".claude")
						}
					} else if label != core.DefaultAccountLabel {
						want[0] = accountHome
					}
					want = append(want, args...)
					if label == core.DefaultAccountLabel && view.Setup != kind+" "+strings.Join(args, " ") {
						t.Errorf("default %s setup changed: %q", kind, view.Setup)
					}
					cmd := exec.Command(shell, "-c", view.Setup)
					cmd.Dir = root
					cmd.Env = []string{"PATH=" + bin, "HOME=default-home", "CODEX_HOME=default-codex", "CLAUDE_CONFIG_DIR=default-claude", "MARKER=expanded"}
					out, err := cmd.CombinedOutput()
					if err != nil || string(out) != strings.Join(want, "\n")+"\n" {
						t.Errorf("%s/%s setup %q: output %q, err %v; want %q", kind, label, view.Setup, out, err, want)
					}
				}
			}
			views, err := svc.List(context.Background(), "owner")
			if err != nil || len(views) != 6 {
				t.Fatalf("List: got %d accounts, err %v", len(views), err)
			}
			for _, view := range views {
				if view.Setup != svc.setup(view.ProviderAccount) {
					t.Errorf("listed setup for %s differs from its persisted account", view.Key)
				}
			}
		})
	}
}

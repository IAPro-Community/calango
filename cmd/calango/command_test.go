package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCommandFixture runs the real main with the arguments of the parent test.
func TestCommandFixture(t *testing.T) {
	raw := os.Getenv("CALANGO_COMMAND_FIXTURE")
	if raw == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatal(err)
	}
	os.Args = append([]string{"calango"}, args...)
	main()
	os.Exit(0)
}

// A mistyped command used to start the daemon and migrate the person's database.
func TestOnlyABareCallStartsTheDaemon(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		args     []string
		wantCode int
		stdout   string
		stderr   string
	}{
		{"help", []string{"help"}, exitOK, "uso: calango", ""},
		{"help flag", []string{"--help"}, exitOK, "uso: calango", ""},
		{"short help flag", []string{"-h"}, exitOK, "uso: calango", ""},
		{"unknown command", []string{"agentes"}, exitError, "", `comando desconhecido: "agentes"`},
		{"unknown flag", []string{"--porta", "1"}, exitError, "", `comando desconhecido: "--porta"`},
		{"extra remote argument", []string{"remote-provision", "extra"}, exitError, "", "remote-provision"},
		{"empty argument", []string{""}, exitError, "", `comando desconhecido: ""`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			args, err := json.Marshal(tc.args)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestCommandFixture$")
			cmd.Env = []string{
				"CALANGO_COMMAND_FIXTURE=" + string(args), "PATH=/nonexistent",
				"HOME=" + filepath.Join(root, "home"), "XDG_CONFIG_HOME=" + filepath.Join(root, "config"),
				"CALANGO_DATA_DIR=" + filepath.Join(root, "profile"), "CALANGO_ADDR=127.0.0.1:0", "CALANGO_MAESTRO=0",
				"CALANGO_VAULT_KEY=" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x66}, 32)),
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err = cmd.Run()
			if ctx.Err() != nil {
				t.Fatalf("the command did not exit: it started the daemon\n%s", stderr.String())
			}
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if code := cmd.ProcessState.ExitCode(); code != tc.wantCode {
				t.Errorf("exit code = %d, want %d\n%s", code, tc.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.stdout) || (tc.stdout == "" && stdout.Len() != 0) {
				t.Errorf("stdout = %q, want %q", stdout.String(), tc.stdout)
			}
			if !strings.Contains(stderr.String(), tc.stderr) || (tc.stderr == "" && stderr.Len() != 0) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.stderr)
			}
			if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
				t.Errorf("the command touched the data folder: %v (%v)", entries, err)
			}
		})
	}
}

// Every command the help promises must be accepted, and the reverse.
func TestHelpListsEveryCommand(t *testing.T) {
	for name := range headlessCommands {
		if !strings.Contains(usageText, "\n  "+name+" ") {
			t.Errorf("help does not list %q", name)
		}
	}
	for name := range localCommands {
		if !strings.Contains(usageText, "\n  "+name+" ") {
			t.Errorf("help does not list %q", name)
		}
	}
	for _, args := range [][]string{nil, {"print-token"}, {"usage-pending"}, {"healthcheck"}, {"ask"}, {"pairing-code"}} {
		var out, errOut bytes.Buffer
		if _, done := answerWithoutDaemon(args, &out, &errOut); done {
			t.Errorf("%v was refused: %s", args, errOut.String())
		}
	}
}

func TestRemoteProvisionOnlyReturnsStablePublicEnrollment(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	var first []byte
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestCommandFixture$")
		cmd.Env = []string{
			`CALANGO_COMMAND_FIXTURE=["remote-provision"]`, "PATH=/nonexistent",
			"HOME=" + root, "CALANGO_DATA_DIR=" + filepath.Join(root, "profile"),
			"CALANGO_VAULT_KEY=" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x89}, 32)),
		}
		result, err := cmd.Output()
		cancel()
		if err != nil {
			t.Fatalf("provisioning failed: %v", err)
		}
		var fields map[string]string
		if json.Unmarshal(result, &fields) != nil || len(fields) != 3 || fields["host_id"] == "" || fields["public_key"] == "" || fields["publisher_hash"] == "" {
			t.Fatal("expected only public enrollment data")
		}
		if first != nil && !bytes.Equal(first, result) {
			t.Fatal("existing identity was replaced")
		}
		first = result
	}
}

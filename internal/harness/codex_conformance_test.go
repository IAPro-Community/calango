package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"calango/internal/conformance"
	"calango/internal/gateway"
)

// fakeCodexWithFixture replays a sanitized JSONL fixture of the Codex exec
// protocol instead of the default happy path.
func fakeCodexWithFixture(t *testing.T, fixture string) (*Codex, string) {
	t.Helper()
	c, dir := newFakeCodex(t)
	raw, err := os.ReadFile(filepath.Join("testdata", "codex", fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "events.jsonl"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return c, dir
}

// TestCodexProtocolFixtures exercises the sanitized fixtures of the Codex
// exec protocol: complete, duplicated, conflicting and out of order events,
// malformed payloads and missing terminal events.
func TestCodexProtocolFixtures(t *testing.T) {
	cases := []struct {
		fixture   string
		chunks    int
		text      string
		tokensIn  int64
		tokensOut int64
		estimated bool
		wantErr   bool
	}{
		{fixture: "exec-complete.jsonl", chunks: 1, text: "hello from fake codex", tokensIn: 7, tokensOut: 3},
		// The same item repeated with the same text is delivered once.
		{fixture: "exec-duplicate-message.jsonl", chunks: 1, text: "hello from fake codex", tokensIn: 7, tokensOut: 3},
		// The SDK owns the ordering rule: a message before thread.started is
		// still delivered exactly once with measured usage.
		{fixture: "exec-out-of-order.jsonl", chunks: 1, text: "hello from fake codex", tokensIn: 7, tokensOut: 3},
		// The same item id with a different text is a protocol error after the
		// first message was already streamed.
		{fixture: "exec-duplicate-conflict.jsonl", chunks: 1, text: "hello from fake codex", wantErr: true},
		// Two different threads in one turn are a protocol error.
		{fixture: "exec-thread-conflict.jsonl", wantErr: true},
		// A truncated event is a protocol error and streams nothing.
		{fixture: "exec-malformed.jsonl", wantErr: true},
		// A turn without terminal usage fails and reports no measured usage.
		{fixture: "exec-missing-terminal.jsonl", chunks: 1, text: "hello from fake codex", wantErr: true},
		// A failed turn streams nothing.
		{fixture: "exec-turn-failed.jsonl", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			c, _ := fakeCodexWithFixture(t, tc.fixture)
			var text string
			chunks := 0
			usage, err := c.Complete(context.Background(), request("say hi"), func(ch gateway.Chunk) {
				chunks++
				text += ch.Text
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if chunks != tc.chunks || text != tc.text {
				t.Errorf("streamed %d chunks %q, want %d chunks %q", chunks, text, tc.chunks, tc.text)
			}
			if usage.TokensIn != tc.tokensIn || usage.TokensOut != tc.tokensOut || usage.Estimated != tc.estimated {
				t.Errorf("usage = %+v, want in=%d out=%d estimated=%v", usage, tc.tokensIn, tc.tokensOut, tc.estimated)
			}
		})
	}
}

// TestCodexSignedOutIsAFailureBeforeDispatch checks that an unusable account
// never reaches the provider and may be replaced by the next account of the
// chain, because nothing was dispatched.
func TestCodexSignedOutIsAFailureBeforeDispatch(t *testing.T) {
	c, dir := newFakeCodex(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_SIGNED_OUT"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	chunks := 0
	_, err := c.Complete(context.Background(), request("hi"), func(gateway.Chunk) { chunks++ })
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v, want ErrSignedOut", err)
	}
	if chunks != 0 {
		t.Fatalf("streamed %d chunks from a signed out CLI", chunks)
	}
	evidence := conformance.Evidence{Outcome: conformance.OutcomeFailedBeforeOutput, Chunks: chunks, BeforeDispatch: true}
	if !evidence.FallbackAllowed() {
		t.Error("a failure before dispatch must allow the next account of the chain")
	}
}

// TestCodexNotInstalledIsAFailureBeforeDispatch checks the same boundary for
// a missing CLI binary.
func TestCodexNotInstalledIsAFailureBeforeDispatch(t *testing.T) {
	c, err := NewCodex(filepath.Join(t.TempDir(), "absent"), t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	chunks := 0
	_, err = c.Complete(context.Background(), request("hi"), func(gateway.Chunk) { chunks++ })
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("err = %v, want ErrNotInstalled", err)
	}
	if chunks != 0 {
		t.Fatalf("streamed %d chunks from a missing CLI", chunks)
	}
	evidence := conformance.Evidence{Outcome: conformance.OutcomeFailedBeforeOutput, Chunks: chunks, BeforeDispatch: true}
	if !evidence.FallbackAllowed() {
		t.Error("a missing CLI must allow the next account of the chain")
	}
}

// TestCodexFailureAfterDispatchNeverFallsBack checks the conservative
// boundary of the native CLI: it may run commands, so a failed turn is never
// retried on another account.
func TestCodexFailureAfterDispatchNeverFallsBack(t *testing.T) {
	c, _ := fakeCodexWithFixture(t, "exec-missing-terminal.jsonl")
	chunks := 0
	_, err := c.Complete(context.Background(), request("hi"), func(gateway.Chunk) { chunks++ })
	if err == nil {
		t.Fatal("expected an error from a turn without terminal usage")
	}
	evidence := conformance.Evidence{
		Outcome:         conformance.OutcomeFailedAfterOutput,
		Chunks:          chunks,
		EffectsPossible: true,
	}
	if evidence.FallbackAllowed() {
		t.Error("a native CLI failure with possible effects must never fall back")
	}
}

// TestCodexCancellationNeverFallsBack checks that a canceled turn stops the
// CLI and does not enable an automatic retry.
func TestCodexCancellationNeverFallsBack(t *testing.T) {
	c, dir := newFakeCodex(t)
	if err := os.WriteFile(filepath.Join(dir, "FAKE_HANG"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	chunks := 0
	_, err := c.Complete(ctx, request("hi"), func(gateway.Chunk) { chunks++ })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	evidence := conformance.Evidence{Outcome: conformance.OutcomeCanceled, Chunks: chunks, Canceled: true, EffectsPossible: true}
	if evidence.FallbackAllowed() {
		t.Error("a canceled turn must never fall back")
	}
}

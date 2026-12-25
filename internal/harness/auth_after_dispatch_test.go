package harness

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"calango/internal/gateway"

	"github.com/IAPro-Community/IAPro-SDK/model"
)

func newFakeAuthProvider(t *testing.T, name string) (gateway.Provider, string, gateway.Request) {
	t.Helper()
	switch name {
	case "codex":
		c, dir := newFakeCodex(t)
		return c, dir, request("synthetic message")
	case "claude":
		c, dir := newFakeClaude(t)
		return c, dir, claudeRequest("synthetic message")
	default:
		t.Fatalf("unexpected fake provider %q", name)
		return nil, "", gateway.Request{}
	}
}

func writeAuthMarker(t *testing.T, dir, marker string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, marker), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertAuthAfterDispatch(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrAuthAfterDispatch) || errors.Is(err, ErrSignedOut) || errors.Is(err, ErrQuotaNotDispatched) {
		t.Fatalf("err = %v, want post-dispatch auth failure only", err)
	}
	if strings.Contains(err.Error(), "fixture-auth-secret") {
		t.Fatal("error leaks provider diagnostic")
	}
}

func TestHarnessAuthFailureAfterDispatch(t *testing.T) {
	for _, tc := range []struct {
		provider string
		in, out  int64
	}{{"codex", 7, 3}, {"claude", 22, 8}} {
		for _, marker := range []string{"FAKE_AUTH_FAIL", "FAKE_AUTH_EXIT_FAIL"} {
			t.Run(tc.provider+"/"+marker, func(t *testing.T) {
				p, dir, req := newFakeAuthProvider(t, tc.provider)
				writeAuthMarker(t, dir, marker)
				var chunks int
				usage, err := p.Complete(context.Background(), req, func(gateway.Chunk) { chunks++ })
				assertAuthAfterDispatch(t, err)
				if _, err := os.Stat(filepath.Join(dir, "args.txt")); err != nil {
					t.Fatal("fake invocation was not reached")
				}
				if marker == "FAKE_AUTH_FAIL" {
					if usage != (gateway.Usage{}) || chunks != 0 {
						t.Fatalf("unreported usage must remain unreported: usage=%+v chunks=%d", usage, chunks)
					}
				} else if usage.Estimated || usage.TokensIn != tc.in || usage.TokensOut != tc.out || chunks != 1 {
					t.Fatalf("reported usage/output lost: usage=%+v chunks=%d", usage, chunks)
				}
			})
		}
	}
}

func TestPostDispatchAuthThroughGateway(t *testing.T) {
	for _, tc := range []struct {
		provider string
		in, out  int64
	}{{"codex", 7, 3}, {"claude", 22, 8}} {
		for _, marker := range []string{"FAKE_AUTH_FAIL", "FAKE_AUTH_EXIT_FAIL"} {
			t.Run(tc.provider+"/"+marker, func(t *testing.T) {
				p, dir, req := newFakeAuthProvider(t, tc.provider)
				writeAuthMarker(t, dir, marker)
				ledger := &memLedger{limit: 1_000_000}
				g := gatewayWith(t, p, ledger)
				usage, err := g.Call(context.Background(), gateway.Caller{AgentID: "agent-1"}, req, nil)
				assertAuthAfterDispatch(t, err)
				if len(ledger.records) != 1 {
					t.Fatalf("records=%d, want 1", len(ledger.records))
				}
				rec := ledger.records[0]
				if rec.CostStatus != gateway.CostUnknown || rec.CostMicros != nil ||
					rec.TokensIn != usage.TokensIn || rec.TokensOut != usage.TokensOut {
					t.Fatalf("record=%+v usage=%+v", rec, usage)
				}
				if marker == "FAKE_AUTH_FAIL" {
					if !usage.Estimated || usage.TokensIn <= 0 || usage.TokensOut != req.MaxOutputTokens {
						t.Fatalf("missing usage must retain reservation estimate: %+v", usage)
					}
				} else if usage.Estimated || usage.TokensIn != tc.in || usage.TokensOut != tc.out {
					t.Fatalf("measured usage lost: %+v", usage)
				}
			})
		}
	}
}

func TestClaudeToolGuardTakesPrecedenceOverAuthFailure(t *testing.T) {
	c, dir := newFakeClaude(t)
	writeAuthMarker(t, dir, "FAKE_AUTH_FAIL")
	writeAuthMarker(t, dir, "FAKE_NATIVE_TOOL")
	var chunks int
	_, err := c.Complete(context.Background(), claudeRequest("synthetic message"), func(gateway.Chunk) { chunks++ })
	if !errors.Is(err, ErrUnexpectedTools) || errors.Is(err, ErrAuthAfterDispatch) || chunks != 0 {
		t.Fatalf("guard=%v chunks=%d", err, chunks)
	}
}

func TestPostDispatchAuthDoesNotMaskCancellationOrGuard(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	auth := errors.New("synthetic auth failure")
	for _, tc := range []struct {
		ctx context.Context
		err error
	}{{canceled, auth}, {context.Background(), context.Canceled},
		{context.Background(), context.DeadlineExceeded}, {context.Background(), ErrQuotaNotDispatched},
		{context.Background(), ErrUnexpectedTools}} {
		if got := postDispatchAuth(tc.ctx, tc.err, model.FailureAuth); got != tc.err {
			t.Fatalf("original error changed: %v -> %v", tc.err, got)
		}
	}
}

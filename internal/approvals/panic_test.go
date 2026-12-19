package approvals_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"calango/internal/approvals"
	"calango/internal/core"
)

func TestPanickingExecutorIsRecordedFailedAndNeverRetried(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	calls := 0
	e.svc.SetExecutor(core.ActionConnectorWrite, func(context.Context, string, string, core.Action) (approvals.Receipt, error) {
		calls++
		panic("boom")
	})

	a := e.request(connectorWrite(`{"title":"panic"}`))
	if _, err := e.svc.Decide(ctx, owner, a.ID, "dev-1", true, false); err != nil {
		t.Fatalf("decide: %v", err)
	}
	receipt := waitReceipt(t, e, a.ID)
	if receipt.Outcome != core.OutcomeFailed || receipt.OutcomeReason == "" {
		t.Fatalf("receipt = %+v, want failed with a reason", receipt)
	}
	if calls != 1 {
		t.Fatalf("executor calls = %d, want 1", calls)
	}
	if n := e.count("approval.executed"); n != 1 {
		t.Fatalf("audit approval.executed = %d, want 1", n)
	}
	if _, err := e.svc.Execute(ctx, owner, a.ID, connectorWrite(`{"title":"panic"}`),
		func(context.Context, core.Action) error {
			t.Fatal("panicked action ran again")
			return nil
		}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second execution error = %v, want conflict", err)
	}
}

func TestDirectExecutorPanicRecordsUnknownWithoutPrivatePayload(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	action := connectorWrite(`{"title":"direct-panic"}`)
	a := e.request(action)
	if _, err := e.svc.Decide(ctx, owner, a.ID, "dev-1", true, false); err != nil {
		t.Fatal(err)
	}
	const private = "synthetic-private-connector-panic"
	calls := 0
	run := func(context.Context, core.Action) (approvals.Receipt, error) {
		calls++
		panic(private)
	}
	got, err := e.svc.ExecuteReceipt(ctx, owner, a.ID, action, run)
	if err != nil || got.Outcome != core.OutcomeFailed || got.OutcomeReason == "" ||
		strings.Contains(got.OutcomeReason, private) || !strings.Contains(got.OutcomeReason, "unknown") {
		t.Fatalf("expected sanitized failed/unknown receipt, error=%v", err)
	}
	if _, err := e.svc.ExecuteReceipt(ctx, owner, a.ID, action, run); !errors.Is(err, core.ErrConflict) || calls != 1 {
		t.Fatalf("retry was not fenced: calls=%d err=%v", calls, err)
	}
	events, err := e.st.ListAudit(ctx, "approval.executed")
	if err != nil || len(events) != 1 || events[0].Facts["panic"] != true || events[0].Facts["digest"] != a.Digest {
		t.Fatalf("missing panic receipt audit: %v", err)
	}
}

func TestDirectExecutorPanicWithReceiptFailureStaysFenced(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	repo := &receiptFailureStore{Store: e.st, fail: true}
	svc, err := approvals.NewService(repo, approvals.DefaultTTL, e.clk.now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	action := email()
	a := e.request(action)
	if _, err := svc.Decide(ctx, owner, a.ID, "dev-1", true, false); err != nil {
		t.Fatal(err)
	}
	calls := 0
	run := func(context.Context, core.Action) (approvals.Receipt, error) {
		calls++
		panic("synthetic-private-panic")
	}
	if _, err := svc.ExecuteReceipt(ctx, owner, a.ID, action, run); err == nil {
		t.Fatal("expected receipt write failure")
	}
	repo.fail = false
	if _, err := svc.ExecuteReceipt(ctx, owner, a.ID, action, run); !errors.Is(err, core.ErrConflict) || calls != 1 {
		t.Fatalf("retry was not fenced after receipt failure: calls=%d err=%v", calls, err)
	}
	restarted, err := approvals.NewService(repo, approvals.DefaultTTL, e.clk.now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := restarted.Reconcile(ctx); n != 1 || err != nil {
		t.Fatalf("reconcile = %d, %v", n, err)
	}
	if _, err := restarted.ExecuteReceipt(ctx, owner, a.ID, action, run); !errors.Is(err, core.ErrConflict) || calls != 1 {
		t.Fatalf("retry was not fenced after restart: calls=%d err=%v", calls, err)
	}
}

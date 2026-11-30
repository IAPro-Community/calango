package approvals_test

import (
	"context"
	"errors"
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

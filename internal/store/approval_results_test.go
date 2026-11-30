package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"calango/internal/core"
)

// resultFixture inserts an approved approval without a receipt and returns it.
func resultFixture(t *testing.T, st *Store, at time.Time) core.Approval {
	t.Helper()
	ctx := context.Background()
	runID := approvalFixture(t, st)
	a := pendingApproval(runID, at)
	if err := st.InsertApproval(ctx, a, auditEvent(strings.Repeat("1", 26), at, "approval.requested")); err != nil {
		t.Fatalf("insert approval: %v", err)
	}
	if err := st.DecideApproval(ctx, ApprovalDecision{
		ID: a.ID, Status: core.ApprovalApproved, DeviceID: "dev-1", At: at,
		Audit: auditEvent(strings.Repeat("2", 26), at, "approval.decided"),
	}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	return a
}

func sealedResult(a core.Approval, at time.Time) ApprovalResult {
	return ApprovalResult{
		ApprovalID: a.ID, OwnerID: "owner", AgentID: a.AgentID, RunID: a.RunID,
		Ciphertext: `{"v":1,"k":"k","p":"p"}`, KeyVersion: 1, SizeBytes: 12,
		CreatedAt: at, ExpiresAt: at.Add(time.Hour),
	}
}

func TestCompleteApprovalStoresResultInTheReceiptTransaction(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	a := resultFixture(t, st, at)
	result := sealedResult(a, at)

	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &result, auditEvent(strings.Repeat("3", 26), at, "approval.executed")); err != nil {
		t.Fatalf("complete with result: %v", err)
	}
	got, err := st.GetApprovalResult(ctx, "owner", a.ID)
	if err != nil || got.Ciphertext != result.Ciphertext || got.KeyVersion != 1 || got.SizeBytes != 12 {
		t.Fatalf("stored result = %+v, %v", got, err)
	}
	receipt, err := st.GetApproval(ctx, "owner", a.ID)
	if err != nil || receipt.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt = %+v, %v", receipt, err)
	}

	// A second receipt cannot run again, so it cannot replace the result either.
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &result, auditEvent(strings.Repeat("4", 26), at, "approval.executed")); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second receipt error = %v, want conflict", err)
	}
}

func TestCompleteApprovalRefusesAResultThatIsNotCompleted(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	a := resultFixture(t, st, at)
	result := sealedResult(a, at)
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeFailed, "boom", &result, auditEvent(strings.Repeat("3", 26), at, "approval.executed")); err == nil {
		t.Fatal("a failed action accepted a stored result")
	}
	if _, err := st.GetApprovalResult(ctx, "owner", a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("result after refused receipt: %v, want not found", err)
	}
}

func TestCompleteApprovalValidatesTheResultScope(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	a := resultFixture(t, st, at)

	mismatched := sealedResult(a, at)
	mismatched.OwnerID = "other-owner"
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &mismatched, auditEvent(strings.Repeat("3", 26), at, "approval.executed")); err == nil {
		t.Fatal("a result bound to another owner was accepted")
	}
	if receipt, err := st.GetApproval(ctx, "owner", a.ID); err != nil || receipt.Outcome != "" {
		t.Fatalf("receipt after refused result = %+v, %v; want no outcome", receipt, err)
	}
	if _, err := st.GetApprovalResult(ctx, "owner", a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("result after refused scope = %v, want not found", err)
	}

	correct := sealedResult(a, at)
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &correct, auditEvent(strings.Repeat("4", 26), at, "approval.executed")); err != nil {
		t.Fatalf("complete with the matching scope: %v", err)
	}
}

func TestApprovalResultIsBoundToOwnerAndApprovalScope(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	a := resultFixture(t, st, at)
	result := sealedResult(a, at)
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &result, auditEvent(strings.Repeat("3", 26), at, "approval.executed")); err != nil {
		t.Fatalf("complete: %v", err)
	}

	if _, err := st.GetApprovalResult(ctx, "other-owner", a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("read by another owner = %v, want not found", err)
	}
	// Moving the row to another run breaks the binding the approval keeps. The run
	// exists, so this is a scope mismatch rather than a broken foreign key.
	otherRun := strings.Repeat("s", 26)
	started := at
	if err := st.AdmitRun(ctx, nil, core.Run{
		ID: otherRun, AgentID: a.AgentID, ConversationID: strings.Repeat("c", 26),
		IdempotencyKey: "key-2", Trigger: "message", Status: core.RunStatus("running"), StartedAt: &started,
	}); err != nil {
		t.Fatalf("insert other run: %v", err)
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE approval_results SET run_id = ? WHERE approval_id = ?`,
		otherRun, a.ID); err != nil {
		t.Fatalf("tamper run: %v", err)
	}
	if _, err := st.GetApprovalResult(ctx, "owner", a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("read with a moved run = %v, want not found", err)
	}
}

func TestApprovalResultExpiryAndRotation(t *testing.T) {
	ctx := context.Background()
	st, err := OpenMemory(ctx)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	a := resultFixture(t, st, at)
	result := sealedResult(a, at)
	result.ExpiresAt = at.Add(time.Minute)
	if err := st.CompleteApproval(ctx, a.ID, core.OutcomeCompleted, "", &result, auditEvent(strings.Repeat("3", 26), at, "approval.executed")); err != nil {
		t.Fatalf("complete: %v", err)
	}

	if err := st.ReplaceApprovalResultCiphertext(ctx, a.ID, "rewrapped", 1, 2); err != nil {
		t.Fatalf("replace ciphertext: %v", err)
	}
	// The compare-and-set refuses a caller that read an older version.
	if err := st.ReplaceApprovalResultCiphertext(ctx, a.ID, "stale", 1, 2); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale rotation error = %v, want conflict", err)
	}
	got, err := st.GetApprovalResult(ctx, "owner", a.ID)
	if err != nil || got.Ciphertext != "rewrapped" || got.KeyVersion != 2 {
		t.Fatalf("rotated row = %+v, %v", got, err)
	}

	removed, err := st.DeleteExpiredApprovalResults(ctx, at.Add(2*time.Minute))
	if err != nil || removed != 1 {
		t.Fatalf("delete expired = (%d, %v), want one", removed, err)
	}
	if _, err := st.GetApprovalResult(ctx, "owner", a.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("result after purge = %v, want not found", err)
	}
	// The receipt is independent from the payload retention.
	receipt, err := st.GetApproval(ctx, "owner", a.ID)
	if err != nil || receipt.Outcome != core.OutcomeCompleted {
		t.Fatalf("receipt after purge = %+v, %v", receipt, err)
	}
}

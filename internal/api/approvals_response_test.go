package api

import (
	"strings"
	"testing"

	"calango/internal/core"
)

func TestApprovalResponseCarriesTheSanitizedOutcomeReason(t *testing.T) {
	reason := "first line\nsecond\tline " + strings.Repeat("x", 300)
	resp := approvalResponseOf(core.Approval{
		ID: "approval-1", AgentID: "agent-1",
		Action: core.Action{Kind: core.ActionConnectorWrite, Target: "notes/id/create"},
		Status: core.ApprovalApproved, Outcome: core.OutcomeFailed, OutcomeReason: reason,
	})
	if resp.OutcomeReason == "" {
		t.Fatal("outcome_reason was dropped")
	}
	if strings.ContainsAny(resp.OutcomeReason, "\n\t") {
		t.Fatalf("outcome_reason kept control characters: %q", resp.OutcomeReason)
	}
	if !strings.HasSuffix(resp.OutcomeReason, "…") {
		t.Fatalf("long reason was not truncated: %q", resp.OutcomeReason)
	}
	if len([]rune(resp.OutcomeReason)) > maxOutcomeReason+1 {
		t.Fatalf("reason length = %d, want at most %d", len([]rune(resp.OutcomeReason)), maxOutcomeReason+1)
	}
}

func TestApprovalResponseOmitsAnEmptyOutcomeReason(t *testing.T) {
	resp := approvalResponseOf(core.Approval{
		ID: "approval-1", AgentID: "agent-1",
		Action: core.Action{Kind: core.ActionConnectorWrite, Target: "notes/id/create"},
		Status: core.ApprovalPending,
	})
	if resp.OutcomeReason != "" {
		t.Fatalf("outcome_reason = %q, want empty", resp.OutcomeReason)
	}
}

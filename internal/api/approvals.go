package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"calango/internal/core"
)

// sensitiveArgKey matches argument names whose value must never reach a screen. The
// arguments come from the tool call of the agent (internal/mcpgw), so a model can put a
// token in them; the product shows them for the decision, not as a secret channel.
var sensitiveArgKey = regexp.MustCompile(`(?i)(token|secret|password|passwd|api[-_]?key|authorization|credential|private[-_]?key|session)`)

// redactedValue replaces the value of a sensitive argument.
const redactedValue = "[redacted]"

// sanitizeArgs masks sensitive arguments for display. It never changes the stored action
// nor its digest: the digest identifies what was approved, and the display shows only
// what the person needs to decide.
func sanitizeArgs(args json.RawMessage) json.RawMessage {
	if len(args) == 0 {
		return json.RawMessage("{}")
	}
	var value map[string]any
	if err := json.Unmarshal(args, &value); err != nil {
		return args
	}
	maskArgs(value)
	clean, err := json.Marshal(value)
	if err != nil {
		return args
	}
	return clean
}

// maskArgs walks the argument object and masks sensitive values. Lists are walked
// too: a secret inside an array of objects must not reach a screen either.
func maskArgs(value any) {
	switch item := value.(type) {
	case map[string]any:
		for key, nested := range item {
			if sensitiveArgKey.MatchString(key) {
				item[key] = redactedValue
				continue
			}
			maskArgs(nested)
		}
	case []any:
		for _, nested := range item {
			maskArgs(nested)
		}
	}
}

// approvalResponse is the Approval schema. Args is always a JSON object.
//
// Digest is the SHA-256 of the canonical action: it identifies the exact snapshot the
// person approved (design.md). OutcomeReason is the reason recorded with the receipt,
// bounded and stripped of control characters; the receipt state itself is the outcome
// enum, so a decision is never presented as a completed execution.
type approvalResponse struct {
	ID      string `json:"id"`
	RunID   string `json:"run_id,omitempty"`
	AgentID string `json:"agent_id"`
	// Seq is the order of the request inside the run.
	Seq int64 `json:"seq"`
	// Action is the kind of the sensitive action, for example connector_write.
	Action string `json:"action"`
	// Target is what the action touches.
	Target string `json:"target"`
	// Args are the sanitized arguments of the action.
	Args json.RawMessage `json:"args"`
	// Digest identifies the approved snapshot.
	Digest string `json:"digest"`
	// Status is the decision state: pending, approved, denied or expired.
	Status string `json:"status"`
	// Outcome is the receipt after the decision: completed, failed or not_run. It is empty
	// while the decision exists but the action has no receipt yet.
	Outcome string `json:"outcome,omitempty"`
	// OutcomeReason is the reason recorded with the receipt, truncated and stripped
	// of control characters. It never carries a secret.
	OutcomeReason string `json:"outcome_reason,omitempty"`
	// DecidedAt is when the decision was taken; empty while pending.
	DecidedAt string `json:"decided_at,omitempty"`
	// ExpiresAt is when a pending request stops being decidable.
	ExpiresAt string `json:"expires_at"`
}

// maxOutcomeReason bounds the reason returned to a client.
const maxOutcomeReason = 200

// sanitizeOutcomeReason keeps the receipt reason readable and bounded. Control
// characters become spaces and a long reason is cut with an ellipsis.
func sanitizeOutcomeReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, reason)
	if len(cleaned) > maxOutcomeReason {
		cleaned = strings.ToValidUTF8(cleaned[:maxOutcomeReason], "") + "…"
	}
	return cleaned
}

func approvalResponseOf(a core.Approval) approvalResponse {
	args := sanitizeArgs(a.Action.Args)
	return approvalResponse{
		ID:            a.ID,
		RunID:         a.RunID,
		AgentID:       a.AgentID,
		Seq:           a.Seq,
		Action:        string(a.Action.Kind),
		Target:        a.Action.Target,
		Args:          args,
		Digest:        a.Digest,
		Status:        string(a.Status),
		Outcome:       string(a.Outcome),
		OutcomeReason: sanitizeOutcomeReason(a.OutcomeReason),
		DecidedAt:     formatTime(valueOrZero(a.DecidedAt)),
		ExpiresAt:     formatTime(a.ExpiresAt),
	}
}

// valueOrZero dereferences an optional time.
func valueOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (h *handler) registerApprovals(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/approvals", h.need(core.PermApprove, h.listApprovals))
	mux.HandleFunc("POST /v1/approvals/{id}/decide", h.need(core.PermApprove, h.decideApproval))
}

func (h *handler) listApprovals(w http.ResponseWriter, r *http.Request) {
	var status core.ApprovalStatus
	if raw := r.URL.Query().Get("status"); raw != "" {
		parsed, err := parseApprovalStatus(raw)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		status = parsed
	}
	list, err := h.approvals.List(r.Context(), h.ownerID, status)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]approvalResponse, 0, len(list))
	for _, a := range list {
		out = append(out, approvalResponseOf(a))
	}
	writeJSON(w, http.StatusOK, out)
}

// decideApproval records the decision of the device that presents the token. That
// device is the decider, so a run can never approve its own action.
func (h *handler) decideApproval(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Decision string `json:"decision"`
		Remember bool   `json:"remember"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	var approve bool
	switch body.Decision {
	case "approve":
		approve = true
	case "deny":
		approve = false
	default:
		writeServiceError(w, fmt.Errorf("%w: decision must be approve or deny", core.ErrInvalidInput))
		return
	}
	a, err := h.approvals.Decide(r.Context(), h.ownerID, r.PathValue("id"), principalOf(r.Context()).deviceID, approve, body.Remember)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, approvalResponseOf(a))
}

func parseApprovalStatus(s string) (core.ApprovalStatus, error) {
	switch st := core.ApprovalStatus(s); st {
	case core.ApprovalPending, core.ApprovalApproved, core.ApprovalDenied, core.ApprovalExpired:
		return st, nil
	}
	return "", fmt.Errorf("%w: status must be pending, approved, denied or expired", core.ErrInvalidInput)
}

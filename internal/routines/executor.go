package routines

import (
	"context"
	"errors"
	"fmt"

	"calango/internal/conversations"
	"calango/internal/core"
)

// Chat is the part of the conversations service that routines use. Every model call still
// goes through the conversations service and the gateway.
type Chat interface {
	CreateDM(ctx context.Context, ownerID, agentID, title string) (core.Conversation, error)
	SendMessage(ctx context.Context, ownerID, conversationID, body, idempotencyKey string) (core.Message, core.Run, error)
	WaitRun(ctx context.Context, ownerID, runID string) (conversations.RunDetail, error)
}

// ErrRecoveryUncertain marks an admitted or interrupted delivery whose outcome
// cannot be proven complete. It must not automatically dispatch a fresh call.
var ErrRecoveryUncertain = errors.New("routine execution requires reconciliation")

type recoveryChat interface {
	RecoverRunByKey(ctx context.Context, ownerID, agentID, conversationID, key string) (core.Run, error)
}

// ChatExecutor runs each routine in a DM of its own: one conversation per routine, one
// agent run per attempt.
type ChatExecutor struct {
	chat Chat
}

// NewChatExecutor builds the executor over the conversations service.
func NewChatExecutor(chat Chat) *ChatExecutor {
	return &ChatExecutor{chat: chat}
}

// Execute sends the routine prompt and waits for the run. Each attempt gets its own
// idempotency key, occurrence plus attempt, so a retry starts a new run instead of
// returning the failed one. The conversation ID is returned even on failure, so a
// retry does not open a second conversation.
func (x *ChatExecutor) Execute(ctx context.Context, r core.Routine, o core.Occurrence) (Result, error) {
	if attempt, interrupted := o.RecoveryAttempt(); interrupted {
		return x.recover(ctx, r, o, attempt)
	}
	var res Result
	convID := r.ConversationID
	if convID == "" {
		conv, err := x.chat.CreateDM(ctx, r.OwnerID, r.AgentID, r.Name)
		if err != nil {
			return res, fmt.Errorf("create routine conversation: %w", err)
		}
		convID = conv.ID
	}
	res.ConversationID = convID

	key := fmt.Sprintf("%s#%d", o.OccurrenceID, o.Attempt)
	_, run, err := x.chat.SendMessage(ctx, r.OwnerID, convID, core.RoutineMessage(r.Prompt), key)
	res.RunID = run.ID
	if err != nil {
		// Admission may have committed before the error reached the caller.
		// Reconcile the same key; never retry admission with a fresh key.
		recovered, recoverErr := x.recover(ctx, r, o, o.Attempt)
		if recovered.RunID != "" {
			return recovered, recoverErr
		}
		return res, ErrRecoveryUncertain
	}

	// Once admitted, even a failed or stopped run may have executed tools.
	// Only a successful, readable result proves completion.
	res, err = x.result(ctx, r.OwnerID, res)
	if err != nil {
		return res, ErrRecoveryUncertain
	}
	return res, nil
}

// recover reconciles the previous admitted run without calling SendMessage.
// An absent or non-successful run is deliberately not replayed: the previous
// attempt might already have performed external effects.
func (x *ChatExecutor) recover(ctx context.Context, r core.Routine, o core.Occurrence, attempt int) (Result, error) {
	chat, ok := x.chat.(recoveryChat)
	if !ok || attempt < 1 {
		return Result{}, ErrRecoveryUncertain
	}
	key := fmt.Sprintf("%s#%d", o.OccurrenceID, attempt)
	run, err := chat.RecoverRunByKey(ctx, r.OwnerID, r.AgentID, r.ConversationID, key)
	if err != nil {
		return Result{}, ErrRecoveryUncertain
	}
	res := Result{RunID: run.ID, ConversationID: run.ConversationID}
	res, err = x.result(ctx, r.OwnerID, res)
	if err != nil {
		return res, ErrRecoveryUncertain
	}
	return res, nil
}

func (x *ChatExecutor) result(ctx context.Context, ownerID string, res Result) (Result, error) {
	detail, err := x.chat.WaitRun(ctx, ownerID, res.RunID)
	if err != nil {
		return res, fmt.Errorf("wait for run %s: %w", res.RunID, err)
	}
	if detail.Run.Status != core.RunDone {
		return res, fmt.Errorf("run %s ended %s: %s", res.RunID, detail.Run.Status, detail.Run.ErrorCode)
	}

	reply, err := conversations.ReplyText(detail.Steps)
	if err != nil {
		return res, err
	}
	sig, _ := core.ParseRoutineSignal(reply)
	res.HadNews = sig.HadNews
	res.Finish = sig.Finish
	return res, nil
}

package conversations

import (
	"context"
	"fmt"

	"calango/internal/core"
)

// RecoverRunByKey locates a previously admitted message run without admitting
// another one. Scope the lookup to the routine's owner, agent and, when known,
// conversation. This is internal to the scheduler, not an HTTP endpoint.
func (s *Service) RecoverRunByKey(ctx context.Context, ownerID, agentID, conversationID, key string) (core.Run, error) {
	run, err := s.cfg.Repo.GetRunByIdempotencyKey(ctx, key)
	if err != nil {
		return core.Run{}, err
	}
	if run.AgentID != agentID || (conversationID != "" && run.ConversationID != conversationID) || run.Trigger != core.TriggerMessage {
		return core.Run{}, fmt.Errorf("%w: recovery run", core.ErrNotFound)
	}
	agent, err := s.authorize(ctx, ownerID, run.ConversationID)
	if err != nil {
		return core.Run{}, err
	}
	if agent.ID != agentID {
		return core.Run{}, fmt.Errorf("%w: recovery agent", core.ErrNotFound)
	}
	msg, err := s.cfg.Repo.GetMessage(ctx, run.SourceMessageID)
	if err != nil {
		return core.Run{}, err
	}
	if msg.AuthorID != ownerID || msg.AuthorKind != core.AuthorPerson || msg.ConversationID != run.ConversationID {
		return core.Run{}, fmt.Errorf("%w: recovery message", core.ErrNotFound)
	}
	return run, nil
}

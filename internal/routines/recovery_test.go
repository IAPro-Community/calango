package routines

import (
	"context"
	"errors"
	"testing"

	"calango/internal/conversations"
	"calango/internal/core"
)

type recoverableChat struct {
	fakeChat
	key string
	run core.Run
	err error
}

func (c *recoverableChat) RecoverRunByKey(_ context.Context, _, _, _, key string) (core.Run, error) {
	c.key = key
	return c.run, c.err
}

func TestInterruptedRoutineReconcilesWithoutDispatch(t *testing.T) {
	for _, tc := range []struct {
		name      string
		run       core.Run
		detail    conversations.RunDetail
		lookupErr error
		wantErr   bool
	}{
		{name: "completed", run: core.Run{ID: "old-run", ConversationID: "old-conv"}, detail: doneRun("ok")},
		{name: "interrupted", run: core.Run{ID: "old-run", ConversationID: "old-conv"}, detail: conversations.RunDetail{Run: core.Run{Status: core.RunFailed}}, wantErr: true},
		{name: "missing", lookupErr: core.ErrNotFound, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := &recoverableChat{fakeChat: fakeChat{detail: tc.detail}, run: tc.run, err: tc.lookupErr}
			o := occurrence(2)
			o.LastError = "interrupted"
			res, err := NewChatExecutor(chat).Execute(context.Background(), routineFor(), o)
			if tc.wantErr {
				if !errors.Is(err, ErrRecoveryUncertain) {
					t.Fatalf("recovery error = %v, want uncertain", err)
				}
			} else if err != nil || res.RunID != "old-run" || res.ConversationID != "old-conv" {
				t.Fatalf("recovered result = %+v, err=%v", res, err)
			}
			if chat.key != "r1@occ#1" || chat.creates != 0 || len(chat.keys) != 0 {
				t.Fatalf("unexpected dispatch: lookup=%q creates=%d keys=%v", chat.key, chat.creates, chat.keys)
			}
		})
	}
}

func TestUncertainRecoveryDoesNotScheduleRetry(t *testing.T) {
	exec := &fakeExec{errs: []error{ErrRecoveryUncertain}}
	e := newEnv(t, exec, at(8, 0))
	r := e.routine(nil)
	e.clk.t = at(9, 0)
	e.tick()
	rows := e.occurrences(r.ID)
	if len(rows) != 1 || rows[0].Status != core.OccurrenceFailed || rows[0].Attempt != 1 {
		t.Fatalf("uncertain occurrence must fail closed: %+v", rows)
	}
	e.clk.t = at(9, 30)
	if n := e.tick(); n != 0 || len(exec.calls) != 1 {
		t.Fatalf("uncertain occurrence retried: ticks=%d calls=%d", n, len(exec.calls))
	}
}

// Two crashes during reconciliation must not shift the lookup from the
// original dispatch to a recovery attempt that never dispatched anything.
func TestRepeatedRecoveryKeepsOriginalDispatch(t *testing.T) {
	e := newEnv(t, &fakeExec{}, at(8, 0))
	r := e.routine(nil)
	e.clk.t = at(9, 0)
	now, ok, err := e.svc.schedule(e.ctx)
	if err != nil || !ok {
		t.Fatalf("schedule: ok=%v err=%v", ok, err)
	}
	due, err := e.st.ListDueOccurrences(e.ctx, now)
	if err != nil || len(due) != 1 {
		t.Fatalf("due occurrences = %+v, err=%v", due, err)
	}
	_, claimed, ok, err := e.svc.claim(e.ctx, due[0], now)
	if err != nil || !ok || claimed.Attempt != 1 {
		t.Fatalf("original claim = %+v, ok=%v err=%v", claimed, ok, err)
	}

	for i := 2; i <= 4; i++ {
		if n, err := e.svc.Start(e.ctx); err != nil || n != 1 {
			t.Fatalf("restart %d: count=%d err=%v", i, n, err)
		}
		_, claimed, ok, err = e.svc.claim(e.ctx, claimed, now)
		if err != nil || !ok || claimed.Attempt != i {
			t.Fatalf("recovery claim = %+v, ok=%v err=%v", claimed, ok, err)
		}
		if original, recovering := claimed.RecoveryAttempt(); !recovering || original != 1 {
			t.Fatalf("recovery target = %d, recovering=%v, want original attempt 1", original, recovering)
		}
	}

	chat := &recoverableChat{
		fakeChat: fakeChat{detail: doneRun("ok")},
		run:      core.Run{ID: "old-run", ConversationID: "old-conv"},
	}
	res, err := NewChatExecutor(chat).Execute(e.ctx, r, claimed)
	if err != nil || res.RunID != "old-run" {
		t.Fatalf("recovered result = %+v, err=%v", res, err)
	}
	if want := claimed.OccurrenceID + "#1"; chat.key != want || chat.creates != 0 || len(chat.keys) != 0 {
		t.Fatalf("lookup=%q want=%q creates=%d dispatched=%v", chat.key, want, chat.creates, chat.keys)
	}
}

func TestMalformedRecoveryMarkerFailsClosed(t *testing.T) {
	for _, marker := range []string{"interrupted:", "interrupted:0", "interrupted:-1", "interrupted:3", "interrupted:invalid"} {
		t.Run(marker, func(t *testing.T) {
			chat := &recoverableChat{fakeChat: fakeChat{detail: doneRun("ok")}}
			o := occurrence(3)
			o.LastError = marker
			_, err := NewChatExecutor(chat).Execute(context.Background(), routineFor(), o)
			if !errors.Is(err, ErrRecoveryUncertain) || chat.key != "" || chat.creates != 0 || len(chat.keys) != 0 {
				t.Fatalf("malformed marker did not fail closed: err=%v lookup=%q creates=%d dispatched=%v", err, chat.key, chat.creates, chat.keys)
			}
		})
	}
}

type ambiguousChat struct {
	recoverableChat
	sendErr error
	waitErr error
}

func (c *ambiguousChat) SendMessage(ctx context.Context, owner, conv, body, key string) (core.Message, core.Run, error) {
	msg, run, err := c.fakeChat.SendMessage(ctx, owner, conv, body, key)
	if c.sendErr != nil {
		return core.Message{}, core.Run{}, c.sendErr
	}
	return msg, run, err
}

func (c *ambiguousChat) WaitRun(ctx context.Context, owner, runID string) (conversations.RunDetail, error) {
	if c.waitErr != nil {
		return conversations.RunDetail{}, c.waitErr
	}
	return c.fakeChat.WaitRun(ctx, owner, runID)
}

func TestAmbiguousAdmissionReconcilesSameKey(t *testing.T) {
	chat := &ambiguousChat{
		recoverableChat: recoverableChat{
			fakeChat: fakeChat{detail: doneRun("ok")},
			run:      core.Run{ID: "committed-run", ConversationID: "conv-1"},
		},
		sendErr: errors.New("admission response lost"),
	}
	res, err := NewChatExecutor(chat).Execute(context.Background(), routineFor(), occurrence(1))
	if err != nil || res.RunID != "committed-run" || res.ConversationID != "conv-1" {
		t.Fatalf("reconciled result = %+v, err=%v", res, err)
	}
	if chat.key != "r1@occ#1" || len(chat.keys) != 1 || chat.keys[0] != chat.key {
		t.Fatalf("lookup=%q sends=%v, want one admission and lookup of same key", chat.key, chat.keys)
	}
}

func TestAmbiguousDeliveryCannotRetryWithFreshKey(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sendErr error
		waitErr error
		detail  conversations.RunDetail
	}{
		{name: "unknown admission", sendErr: errors.New("admission response lost")},
		{name: "lost wait response", waitErr: errors.New("connection lost")},
		{name: "failed run", detail: conversations.RunDetail{Run: core.Run{Status: core.RunFailed}}},
		{name: "stopped run", detail: conversations.RunDetail{Run: core.Run{Status: core.RunStopped}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := &ambiguousChat{
				recoverableChat: recoverableChat{
					fakeChat: fakeChat{detail: tc.detail},
					err:      core.ErrNotFound,
				},
				sendErr: tc.sendErr,
				waitErr: tc.waitErr,
			}
			res, err := NewChatExecutor(chat).Execute(context.Background(), routineFor(), occurrence(1))
			if !errors.Is(err, ErrRecoveryUncertain) || len(chat.keys) != 1 {
				t.Fatalf("result=%+v err=%v sends=%v, want one send and uncertain outcome", res, err, chat.keys)
			}
			if tc.sendErr == nil && res.RunID != "run-r1@occ#1" {
				t.Fatalf("admitted run identity was lost: %+v", res)
			}
			if tc.sendErr != nil && chat.key != "r1@occ#1" {
				t.Fatalf("missing lookup of ambiguous admission: %q", chat.key)
			}
		})
	}
}

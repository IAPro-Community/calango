package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"calango/internal/gateway"
)

type journalFixtureProvider struct {
	calls      int
	admissions int
	onAdmit    func(context.Context) error
	finished   int
}

func (p *journalFixtureProvider) Admit(ctx context.Context, _ *gateway.Request) (func(error) error, error) {
	p.admissions++
	if p.onAdmit != nil {
		if err := p.onAdmit(ctx); err != nil {
			return nil, err
		}
	}
	return func(error) error {
		p.finished++
		return nil
	}, nil
}

func (p *journalFixtureProvider) Name() string { return "fixture" }

func (p *journalFixtureProvider) Complete(context.Context, gateway.Request, func(gateway.Chunk)) (gateway.Usage, error) {
	p.calls++
	return gateway.Usage{TokensIn: 2, TokensOut: 3}, nil
}

func TestUsageAttemptSurvivesRestartAndSettlementFailure(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "journal.db")
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	agent, other := strings.Repeat("a", 26), strings.Repeat("b", 26)
	open := func() *Store {
		t.Helper()
		st, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
	st := open()
	for _, id := range []string{agent, other} {
		if _, err := st.db.ExecContext(ctx, `INSERT INTO agents
			(id, owner_id, name, token_limit_month, created_at, updated_at)
			VALUES (?, 'owner', 'Assistant', 100, ?, ?)`, id, now.Format(usageTimeLayout), now.Format(usageTimeLayout)); err != nil {
			t.Fatal(err)
		}
	}
	pending := gateway.UsageAttempt{ID: strings.Repeat("1", 26), At: now, Caller: gateway.Caller{AgentID: agent},
		Provider: "fixture", Model: "m", EstimatedTokens: 10}
	if err := st.BeginUsageAttempt(ctx, pending); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st = open()
	provider := &journalFixtureProvider{}
	seq := 1
	g, err := gateway.New(gateway.Config{
		Ledger: st, Providers: []gateway.Provider{provider}, Now: func() time.Time { return now },
		NewID: func(time.Time) (string, error) {
			seq++
			return strings.Repeat(string(rune('0'+seq)), 26), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := gateway.Request{Provider: "fixture", Model: "m", MaxOutputTokens: 10}
	if _, err := g.Call(ctx, pending.Caller, req, nil); !errors.Is(err, gateway.ErrLedger) || provider.calls != 0 || provider.admissions != 0 {
		t.Fatalf("pending attempt did not fence restart before admission: %v", err)
	}
	if _, err := g.Call(ctx, gateway.Caller{AgentID: other}, req, nil); err != nil || provider.calls != 1 {
		t.Fatalf("unrelated agent blocked: %v", err)
	}
	rec := gateway.Record{ID: pending.ID, At: now, Caller: pending.Caller, Provider: pending.Provider,
		Model: pending.Model, TokensIn: 2, TokensOut: 3, CostStatus: gateway.CostUnknown}
	wrong := rec
	wrong.Model = "other-model"
	if err := st.SettleUsageAttempt(ctx, wrong); !errors.Is(err, gateway.ErrLedger) {
		t.Fatalf("mismatched settlement: %v", err)
	}
	// Force the insert after the matching delete to fail. The transaction must
	// restore the pending row, rather than lose the fence.
	invalid := rec
	invalid.CostStatus = gateway.CostKnown
	if err := st.SettleUsageAttempt(ctx, invalid); err == nil {
		t.Fatal("invalid settlement succeeded")
	}
	if _, err := g.Call(ctx, pending.Caller, req, nil); !errors.Is(err, gateway.ErrLedger) || provider.calls != 1 || provider.admissions != 1 {
		t.Fatalf("failed settlement removed fence: %v", err)
	}
	if err := st.SettleUsageAttempt(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := st.SettleUsageAttempt(ctx, rec); !errors.Is(err, gateway.ErrLedger) {
		t.Fatalf("duplicate settlement: %v", err)
	}
	if _, err := g.Call(ctx, pending.Caller, req, nil); err != nil || provider.calls != 2 {
		t.Fatalf("settled attempt still blocked: %v", err)
	}
	total, err := st.MonthlyTokens(ctx, agent, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil || total != 10 {
		t.Fatalf("usage after settlement = %d, %v", total, err)
	}
	var count int
	if err := st.db.QueryRowContext(ctx, "SELECT count(*) FROM usage_attempts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("pending attempts = %d, %v", count, err)
	}
}

func TestUsageAttemptRechecksBudgetAfterAdmission(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	agent := strings.Repeat("a", 26)
	if _, err := st.db.ExecContext(ctx, `INSERT INTO agents
		(id, owner_id, name, token_limit_month, created_at, updated_at)
		VALUES (?, 'owner', 'Assistant', 100, ?, ?)`, agent, now.Format(usageTimeLayout), now.Format(usageTimeLayout)); err != nil {
		t.Fatal(err)
	}

	// Simulate a budget change between the gateway reservation and the journal
	// transaction. The final gate must refuse without dispatch or a pending row.
	provider := &journalFixtureProvider{
		onAdmit: func(ctx context.Context) error {
			_, err := st.db.ExecContext(ctx, "UPDATE agents SET token_limit_month = 1 WHERE id = ?", agent)
			return err
		},
	}
	g, err := gateway.New(gateway.Config{
		Ledger: st, Providers: []gateway.Provider{provider}, Now: func() time.Time { return now },
		NewID: func(time.Time) (string, error) { return strings.Repeat("1", 26), nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	who := gateway.Caller{AgentID: agent}
	req := gateway.Request{Provider: "fixture", Model: "m", MaxOutputTokens: 10}
	if _, err := g.Call(ctx, who, req, nil); !errors.Is(err, gateway.ErrBudgetExceeded) || errors.Is(err, gateway.ErrLedger) {
		t.Fatalf("budget refusal = %v, want budget exceeded without ledger error", err)
	}
	if provider.calls != 0 || provider.admissions != 1 || provider.finished != 1 {
		t.Fatalf("dispatch/admission/finish = %d/%d/%d, want 0/1/1", provider.calls, provider.admissions, provider.finished)
	}
	if err := st.CheckUsageAttempt(ctx, agent); err != nil {
		t.Fatalf("budget refusal left a pending attempt: %v", err)
	}
	if total, err := st.MonthlyTokens(ctx, agent, now.Add(-time.Hour), now.Add(time.Hour)); err != nil || total != 0 {
		t.Fatalf("usage after refusal = %d, %v", total, err)
	}

	provider.onAdmit = nil
	if _, err := st.db.ExecContext(ctx, "UPDATE agents SET token_limit_month = 100 WHERE id = ?", agent); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Call(ctx, who, req, nil); err != nil || provider.calls != 1 {
		t.Fatalf("restored budget did not permit a new call: %v", err)
	}
	if err := st.CheckUsageAttempt(ctx, agent); err != nil {
		t.Fatalf("successful call left a pending attempt: %v", err)
	}
}

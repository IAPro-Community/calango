package gateway

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

type failingUsageLedger struct {
	memLedger
	fail bool
}

func (l *failingUsageLedger) RecordUsage(ctx context.Context, rec Record) error {
	if l.fail {
		return errors.New("injected usage write failure")
	}
	return l.memLedger.RecordUsage(ctx, rec)
}

func TestUsageWriteFailureBlocksFurtherCallsForSameAgent(t *testing.T) {
	ledger := &failingUsageLedger{
		memLedger: memLedger{limits: map[string]int64{"agent": 100, "other": 100}},
		fail:      true,
	}
	p := &fakeProvider{usage: Usage{TokensIn: 2, TokensOut: 3}}
	g, err := New(Config{
		Ledger: ledger, Providers: []Provider{p},
		Now:   func() time.Time { return testNow },
		NewID: func(time.Time) (string, error) { return "usage-id", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := g.Call(ctx, Caller{AgentID: "agent"}, fakeRequest("m", 10), nil); !errors.Is(err, ErrLedger) {
		t.Fatalf("missing write error: %v", err)
	}
	ledger.fail = false
	if _, err := g.Call(ctx, Caller{AgentID: "agent"}, fakeRequest("m", 1), nil); !errors.Is(err, ErrLedger) {
		t.Fatalf("uncertain accounting should remain fenced: %v", err)
	}
	if p.calls != 1 || len(ledger.snapshot()) != 0 {
		t.Fatal("fenced call dispatched or manufactured a ledger row")
	}
	if _, err := g.Call(ctx, Caller{AgentID: "other"}, fakeRequest("m", 10), nil); err != nil {
		t.Fatalf("unrelated agent should still work: %v", err)
	}
	if p.calls != 2 || len(ledger.snapshot()) != 1 {
		t.Fatal("unrelated agent usage missing")
	}
}

func TestOverflowingReportedTokensUseReservationEstimate(t *testing.T) {
	ledger := &memLedger{limits: map[string]int64{"agent": 100}}
	p := &fakeProvider{usage: Usage{TokensIn: math.MaxInt64, TokensOut: 1}}
	g := newTestGateway(t, ledger, p, PriceTable{}, nil)
	got, err := g.Call(context.Background(), Caller{AgentID: "agent"}, fakeRequest("m", 10), nil)
	if err == nil || got != (Usage{TokensOut: 10, Estimated: true}) {
		t.Fatalf("overflowing usage = %+v, error = %v", got, err)
	}
	rows := ledger.snapshot()
	if len(rows) != 1 || rows[0].TokensIn != 0 || rows[0].TokensOut != 10 {
		t.Fatal("overflowing usage reached ledger")
	}
}

func TestReservationFailsClosedWhenAlreadyOverBudget(t *testing.T) {
	ledger := &memLedger{limits: map[string]int64{"agent": 1}}
	ledger.records = []Record{{At: testNow, Caller: Caller{AgentID: "agent"}, TokensIn: math.MaxInt64}}
	p := &fakeProvider{}
	g := newTestGateway(t, ledger, p, PriceTable{}, nil)
	// Model a previous in-flight reservation whose actual usage has not
	// yet been written. Old subtraction would wrap into a positive value.
	g.reserved["agent"] = 10
	if _, err := g.Call(context.Background(), Caller{AgentID: "agent"}, fakeRequest("m", 1), nil); !errors.Is(err, ErrBudgetExceeded) || p.calls != 0 {
		t.Fatalf("overflowing remaining budget allowed dispatch: %v", err)
	}
}

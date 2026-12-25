package devices

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/store"
)

// wrongCodes sends n well-formed codes that were never issued.
func wrongCodes(t *testing.T, svc *Service, n int) {
	t.Helper()
	for range n {
		if _, err := svc.Pair(context.Background(), "ZZZZZZZZ", "Phone", "ios"); !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("wrong code: err = %v, want ErrUnauthorized", err)
		}
	}
}

func TestRepeatedWrongCodesRevokeEveryPendingCode(t *testing.T) {
	clock := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	svc := newTestService(t, &clock)
	ctx := context.Background()
	codes := []string{issueCode(t, svc, core.ScopeFull), issueCode(t, svc, core.ScopeRead)}

	wrongCodes(t, svc, core.PairingMaxFailures)
	for _, code := range codes {
		if _, err := svc.Pair(ctx, code, "Phone", "ios"); !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("pending code after the limit: err = %v, want ErrUnauthorized", err)
		}
	}
	// O dono gera outro código no nó e segue a vida: a contagem recomeçou.
	if _, err := svc.Pair(ctx, issueCode(t, svc, core.ScopeFull), "Phone", "ios"); err != nil {
		t.Fatalf("new code after the revocation: %v", err)
	}
}

func TestWrongCodesBelowTheLimitKeepThePendingCode(t *testing.T) {
	clock := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	svc := newTestService(t, &clock)
	ctx := context.Background()
	for range 2 { // um acerto zera a contagem, então a segunda rodada também passa
		code := issueCode(t, svc, core.ScopeRead)
		wrongCodes(t, svc, core.PairingMaxFailures-1)
		if _, err := svc.Pair(ctx, code, "Phone", "ios"); err != nil {
			t.Fatalf("right code below the limit: %v", err)
		}
	}
}

func TestMalformedCodesDoNotCount(t *testing.T) {
	clock := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	svc := newTestService(t, &clock)
	ctx := context.Background()
	code := issueCode(t, svc, core.ScopeRead)
	for range core.PairingMaxFailures * 2 {
		if _, err := svc.Pair(ctx, "abc", "Phone", "ios"); !errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("malformed code: err = %v", err)
		}
	}
	if _, err := svc.Pair(ctx, code, "Phone", "ios"); err != nil {
		t.Fatalf("right code after malformed ones: %v", err)
	}
}

func TestParallelWrongCodesRevokeOnceAndAreAudited(t *testing.T) {
	database, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := &countingRepo{Store: database}
	svc, err := NewService(repo, time.Now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	issueCode(t, svc, core.ScopeFull)
	var wg sync.WaitGroup
	for range core.PairingMaxFailures {
		wg.Go(func() { _, _ = svc.Pair(context.Background(), "ZZZZZZZZ", "Phone", "ios") })
	}
	wg.Wait()
	if len(repo.events) != 1 || repo.removed != 1 {
		t.Fatalf("revocations = %d, codes removed = %d, want 1 and 1", len(repo.events), repo.removed)
	}
	if ev := repo.events[0]; ev.Action != "pairing_code.revoked" || ev.ActorKind != "system" || ev.Facts["reason"] != "too_many_failures" {
		t.Fatalf("audit event = %+v", ev)
	}
}

// Sem a gravação da revogação, a contagem não zera e a próxima tentativa revoga.
func TestFailedRevocationIsRetried(t *testing.T) {
	database, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := &countingRepo{Store: database, failNext: true}
	svc, err := NewService(repo, time.Now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	issueCode(t, svc, core.ScopeFull)
	wrongCodes(t, svc, core.PairingMaxFailures-1)
	if _, err := svc.Pair(context.Background(), "ZZZZZZZZ", "Phone", "ios"); err == nil || errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("failed revocation: err = %v, want a storage error", err)
	}
	wrongCodes(t, svc, 1)
	if repo.removed != 1 {
		t.Fatalf("codes removed = %d, want 1", repo.removed)
	}
}

type countingRepo struct {
	*store.Store
	failNext bool
	events   []core.AuditEvent
	removed  int64
}

func (r *countingRepo) RevokePendingPairingCodes(ctx context.Context, ev core.AuditEvent) (int64, error) {
	if r.failNext {
		r.failNext = false
		return 0, errors.New("disk full")
	}
	n, err := r.Store.RevokePendingPairingCodes(ctx, ev)
	r.events = append(r.events, ev)
	r.removed += n
	return n, err
}

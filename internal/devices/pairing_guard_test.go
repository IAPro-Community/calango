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

// Enquanto a revogação devida não é gravada, nenhum código entra nem sai.
func TestOwedRevocationFailsClosedUntilStored(t *testing.T) {
	database, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	repo := &countingRepo{Store: database, failures: 3}
	svc, err := NewService(repo, time.Now, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	code := issueCode(t, svc, core.ScopeFull)
	wrongCodes(t, svc, core.PairingMaxFailures-1)
	blocked := func(what string, err error) {
		t.Helper()
		if err == nil || errors.Is(err, core.ErrUnauthorized) {
			t.Fatalf("%s with the revocation owed: err = %v, want a storage error", what, err)
		}
	}
	_, err = svc.Pair(ctx, "ZZZZZZZZ", "Phone", "ios")
	blocked("wrong code", err)
	_, err = svc.Pair(ctx, code, "Phone", "ios")
	blocked("right code", err)
	_, err = svc.CreatePairingCode(ctx, testOwner, testActor, core.ScopeRead)
	blocked("new code", err)

	// O disco voltou: a revogação é gravada antes de emitir, e só o código novo vale.
	fresh := issueCode(t, svc, core.ScopeRead)
	if repo.removed != 1 {
		t.Fatalf("codes removed = %d, want 1", repo.removed)
	}
	if _, err := svc.Pair(ctx, code, "Phone", "ios"); !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("old code after recovery: err = %v, want ErrUnauthorized", err)
	}
	if _, err := svc.Pair(ctx, fresh, "Phone", "ios"); err != nil {
		t.Fatalf("new code after recovery: %v", err)
	}
}

// A revogação e o evento de auditoria são uma só transação: sem auditoria, o código fica.
func TestRevocationAndAuditAreAtomic(t *testing.T) {
	clock := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	database, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	svc, err := NewService(database, func() time.Time { return clock }, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	code := issueCode(t, svc, core.ScopeRead)
	bad := core.AuditEvent{At: clock, ActorKind: "system", Action: "pairing_code.revoked"} // sem id
	if _, err := database.RevokePendingPairingCodes(context.Background(), bad); err == nil {
		t.Fatal("revocation without a valid audit event must fail")
	}
	if _, err := svc.Pair(context.Background(), code, "Phone", "ios"); err != nil {
		t.Fatalf("code after a rolled back revocation: %v", err)
	}
}

// O código que expira enquanto a chamada espera a vez não pode ser aceito.
func TestCodeExpiringWhileWaitingIsRejected(t *testing.T) {
	database, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	var mu sync.Mutex
	clock := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	reads := make(chan struct{}, 8)
	svc, err := NewService(database, func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		reads <- struct{}{}
		return clock
	}, core.NewID)
	if err != nil {
		t.Fatal(err)
	}
	code := issueCode(t, svc, core.ScopeRead)
	<-reads

	svc.pairMu.Lock() // outra tentativa está na frente
	result := make(chan error, 1)
	go func() {
		_, err := svc.Pair(context.Background(), code, "Phone", "ios")
		result <- err
	}()
	select {
	case <-reads:
		t.Error("the clock was read before the wait")
	case <-time.After(200 * time.Millisecond):
	}
	mu.Lock()
	clock = clock.Add(core.PairingCodeTTL)
	mu.Unlock()
	svc.pairMu.Unlock()
	if err := <-result; !errors.Is(err, core.ErrUnauthorized) {
		t.Fatalf("code expired while waiting: err = %v, want ErrUnauthorized", err)
	}
}

type countingRepo struct {
	*store.Store
	failures int
	events   []core.AuditEvent
	removed  int64
}

func (r *countingRepo) RevokePendingPairingCodes(ctx context.Context, ev core.AuditEvent) (int64, error) {
	if r.failures > 0 {
		r.failures--
		return 0, errors.New("disk full")
	}
	n, err := r.Store.RevokePendingPairingCodes(ctx, ev)
	r.events = append(r.events, ev)
	r.removed += n
	return n, err
}

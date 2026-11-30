package mcpgw

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"calango/internal/core"
	"calango/internal/store"
	"calango/internal/vault"
)

// memResultStore is an in-memory ResultStore keyed by owner and approval, so the
// sealing rules can be tested without a database.
type memResultStore struct {
	mu   sync.Mutex
	rows map[string]store.ApprovalResult
}

func newMemResultStore() *memResultStore {
	return &memResultStore{rows: make(map[string]store.ApprovalResult)}
}

func resultKey(ownerID, approvalID string) string { return ownerID + "|" + approvalID }

func (m *memResultStore) put(r store.ApprovalResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[resultKey(r.OwnerID, r.ApprovalID)] = r
}

func (m *memResultStore) GetApprovalResult(_ context.Context, ownerID, approvalID string) (store.ApprovalResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[resultKey(ownerID, approvalID)]
	if !ok {
		return store.ApprovalResult{}, core.ErrNotFound
	}
	return r, nil
}

func (m *memResultStore) ListApprovalResults(_ context.Context, ownerID string) ([]store.ApprovalResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.ApprovalResult
	for _, r := range m.rows {
		if r.OwnerID == ownerID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memResultStore) ReplaceApprovalResultCiphertext(_ context.Context, approvalID, ciphertext string, fromVersion, toVersion int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, r := range m.rows {
		if r.ApprovalID == approvalID {
			if r.KeyVersion != fromVersion {
				return core.ErrConflict
			}
			r.Ciphertext, r.KeyVersion = ciphertext, toVersion
			m.rows[k] = r
			return nil
		}
	}
	return core.ErrNotFound
}

func (m *memResultStore) ConsumeApprovalResult(_ context.Context, approvalID, ciphertext string, keyVersion int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, r := range m.rows {
		if r.ApprovalID != approvalID {
			continue
		}
		if r.Ciphertext != ciphertext || r.KeyVersion != keyVersion {
			return false, nil
		}
		delete(m.rows, k)
		return true, nil
	}
	return false, nil
}

func (m *memResultStore) DeleteExpiredApprovalResults(_ context.Context, now time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var removed int64
	for k, r := range m.rows {
		if !now.Before(r.ExpiresAt) {
			delete(m.rows, k)
			removed++
		}
	}
	return removed, nil
}

func testKeys(t *testing.T, versions ...int) vault.MasterKeys {
	t.Helper()
	keys := make(map[int][]byte, len(versions))
	for _, v := range versions {
		keys[v] = bytes.Repeat([]byte{byte(0x40 + v)}, 32)
	}
	mk, err := vault.NewMasterKeys(keys)
	if err != nil {
		t.Fatalf("master keys: %v", err)
	}
	return mk
}

func newTestResults(t *testing.T, repo ResultStore, keys vault.MasterKeys, ttl time.Duration, now func() time.Time) *Results {
	t.Helper()
	r, err := NewResults(repo, keys, ttl, now)
	if err != nil {
		t.Fatalf("new results: %v", err)
	}
	return r
}

func TestResultSizeRejectsOversizedContentBeforeMarshal(t *testing.T) {
	huge := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("x", 8<<20)}}}
	if _, ok := rawResultSize(huge); ok {
		t.Fatal("8 MiB of content was accepted")
	}
	fitting := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("x", MaxResultBytes/2)}}}
	size, ok := rawResultSize(fitting)
	if !ok || size != MaxResultBytes/2 {
		t.Fatalf("fitting size = %d, %v", size, ok)
	}
	structured := &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: "ok"}},
		StructuredContent: map[string]any{"blob": strings.Repeat("y", MaxResultBytes)},
	}
	if _, ok := rawResultSize(structured); ok {
		t.Fatal("oversized structured content was accepted")
	}
}

func TestSealStoresCiphertextAndReadIsRepeatable(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	payload := []byte(`{"content":[{"type":"text","text":"created note"}]}`)

	sealed, err := r.Seal("owner", "agent", "run", "approval-1", payload)
	if err != nil || sealed == nil {
		t.Fatalf("seal: %v, %v", sealed, err)
	}
	if strings.Contains(sealed.Ciphertext, "created note") {
		t.Fatal("ciphertext contains the plaintext")
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})

	first, err := r.read(ctx, "owner", "approval-1")
	if err != nil || !bytes.Equal(first, payload) {
		t.Fatalf("first read = %q, %v", first, err)
	}
	first[0] = 'X'
	again, err := r.read(ctx, "owner", "approval-1")
	if err != nil || !bytes.Equal(again, payload) {
		t.Fatalf("second read = %q, %v; reads must not consume or mutate", again, err)
	}
}

func TestSealBoundsPayload(t *testing.T) {
	r := newTestResults(t, newMemResultStore(), testKeys(t, 1), time.Hour, nil)
	if sealed, err := r.Seal("owner", "agent", "run", "approval-1", nil); err != nil || sealed != nil {
		t.Fatalf("empty payload = %v, %v; want nil, nil", sealed, err)
	}
	if _, err := r.Seal("owner", "agent", "run", "approval-1", make([]byte, MaxResultBytes+1)); !errors.Is(err, ErrResultTooLarge) {
		t.Fatalf("oversized payload error = %v, want ErrResultTooLarge", err)
	}
	if _, err := r.Seal("owner", "agent", "run", "approval-1", make([]byte, MaxResultBytes)); err != nil {
		t.Fatalf("payload at the limit: %v", err)
	}
}

func TestExpiredResultIsUnavailableThenPurged(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	sealed, err := r.Seal("owner", "agent", "run", "approval-1", []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})
	if _, err := r.read(ctx, "owner", "approval-1"); err != nil {
		t.Fatalf("read before expiry: %v", err)
	}

	clk = clk.Add(time.Hour)
	if _, err := r.read(ctx, "owner", "approval-1"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("expired read error = %v, want unavailable", err)
	}
	n, err := r.Purge(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge = (%d, %v), want one removed", n, err)
	}
	if n, _ := r.Purge(ctx); n != 0 {
		t.Fatalf("second purge removed %d", n)
	}
}

func TestMovedOrTamperedEnvelopeIsUnavailable(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	sealed, err := r.Seal("owner-a", "agent-a", "run-a", "approval-1", []byte("secret payload"))
	if err != nil {
		t.Fatal(err)
	}
	// A ciphertext sealed for owner A is moved to an approval of owner B: the scope
	// recorded in the row no longer matches the AAD, so it cannot be opened.
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-9", OwnerID: "owner-b", AgentID: "agent-b", RunID: "run-b",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})
	if _, err := r.read(ctx, "owner-b", "approval-9"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("moved envelope error = %v, want unavailable", err)
	}

	corrupt := sealed.Ciphertext
	corrupt = strings.Replace(corrupt, `"p":"`, `"p":"A`, 1)
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner-a", AgentID: "agent-a", RunID: "run-a",
		Ciphertext: corrupt, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})
	if _, err := r.read(ctx, "owner-a", "approval-1"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("corrupt envelope error = %v, want unavailable", err)
	}
}

func TestResultIsBoundToOwner(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	sealed, err := r.Seal("owner-a", "agent", "run", "approval-1", []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner-a", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})
	if _, err := r.read(ctx, "owner-b", "approval-1"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("other owner read error = %v, want unavailable", err)
	}
}

func TestRotateRewrapsHealthyRowsAndSkipsUnreadableOnes(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	oldSeal := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	put := func(id string, plain string) {
		t.Helper()
		sealed, err := oldSeal.Seal("owner", "agent", "run", id, []byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		repo.put(store.ApprovalResult{
			ApprovalID: id, OwnerID: "owner", AgentID: "agent", RunID: "run",
			Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
			CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
		})
	}
	put("healthy-1", "payload one")
	put("healthy-2", "payload two")
	repo.put(store.ApprovalResult{
		ApprovalID: "broken", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: `{"v":1,"k":"AA","p":"AA"}`, KeyVersion: 1, SizeBytes: 5,
		CreatedAt: clk, ExpiresAt: clk.Add(time.Hour),
	})

	rotated := newTestResults(t, repo, testKeys(t, 1, 2), time.Hour, func() time.Time { return clk })
	n, skipped, err := rotated.Rotate(ctx, "owner")
	if err != nil || n != 2 {
		t.Fatalf("rotate = (%d, %v), want two healthy rows", n, err)
	}
	if len(skipped) != 1 || skipped[0] != "broken" {
		t.Fatalf("skipped = %v, want [broken]", skipped)
	}
	for _, id := range []string{"healthy-1", "healthy-2"} {
		row, err := repo.GetApprovalResult(ctx, "owner", id)
		if err != nil || row.KeyVersion != 2 {
			t.Fatalf("row %s after rotate = %+v, %v", id, row, err)
		}
	}
	broken, err := repo.GetApprovalResult(ctx, "owner", "broken")
	if err != nil || broken.KeyVersion != 1 {
		t.Fatalf("broken row changed: %+v, %v", broken, err)
	}
}

func TestRotateRewrapsUnderCurrentVersion(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	oldSeal := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	sealed, err := oldSeal.Seal("owner", "agent", "run", "approval-1", []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})

	rotated := newTestResults(t, repo, testKeys(t, 1, 2), time.Hour, func() time.Time { return clk })
	n, _, err := rotated.Rotate(ctx, "owner")
	if err != nil || n != 1 {
		t.Fatalf("rotate = (%d, %v), want one", n, err)
	}
	row, err := repo.GetApprovalResult(ctx, "owner", "approval-1")
	if err != nil || row.KeyVersion != 2 {
		t.Fatalf("row after rotate = %+v, %v", row, err)
	}
	if plain, err := rotated.read(ctx, "owner", "approval-1"); err != nil || string(plain) != "payload" {
		t.Fatalf("read after rotate = %q, %v", plain, err)
	}
	if n, _, err := rotated.Rotate(ctx, "owner"); err != nil || n != 0 {
		t.Fatalf("second rotate = (%d, %v), want none", n, err)
	}
	// The old key material is still required to read a row that was not rewrapped.
	stale := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	if _, err := stale.read(ctx, "owner", "approval-1"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("read with the old key only = %v, want unavailable", err)
	}
}

func TestRotateLeavesRowsUntouchedWithoutTheirKey(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	sealer := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	sealed, err := sealer.Seal("owner", "agent", "run", "approval-1", []byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})
	before, _ := repo.GetApprovalResult(ctx, "owner", "approval-1")

	// Version 2 is current but the v1 key is gone: the envelope cannot be opened, so
	// the row is reported and left untouched instead of stopping the daemon.
	rotated := newTestResults(t, repo, testKeys(t, 2), time.Hour, func() time.Time { return clk })
	n, skipped, err := rotated.Rotate(ctx, "owner")
	if err != nil || n != 0 || len(skipped) != 1 {
		t.Fatalf("rotate = (%d, %v, %v), want one skipped row and no error", n, skipped, err)
	}
	after, _ := repo.GetApprovalResult(ctx, "owner", "approval-1")
	if after != before {
		t.Fatalf("row changed during a failed rotation: %+v", after)
	}
}

func TestConcurrentReadsOfOneResult(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	payload := []byte("payload")
	sealed, err := r.Seal("owner", "agent", "run", "approval-1", payload)
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := r.read(ctx, "owner", "approval-1")
			if err != nil || !bytes.Equal(got, payload) {
				errs <- errors.New("concurrent read returned a different payload")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// TestConcurrentConsumeDeliversOnce proves the delivery point is the conditional delete:
// when several turns race for the same receipt, exactly one receives the payload and the
// others are told it was already retrieved. A best-effort delete would let two readers
// return the same payload.
func TestConcurrentConsumeDeliversOnce(t *testing.T) {
	ctx := context.Background()
	clk := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := newMemResultStore()
	r := newTestResults(t, repo, testKeys(t, 1), time.Hour, func() time.Time { return clk })
	payload := []byte("payload")
	sealed, err := r.Seal("owner", "agent", "run", "approval-1", payload)
	if err != nil {
		t.Fatal(err)
	}
	repo.put(store.ApprovalResult{
		ApprovalID: "approval-1", OwnerID: "owner", AgentID: "agent", RunID: "run",
		Ciphertext: sealed.Ciphertext, KeyVersion: sealed.KeyVersion, SizeBytes: sealed.SizeBytes,
		CreatedAt: clk, ExpiresAt: sealed.ExpiresAt,
	})

	var granted atomic.Int32
	var wg sync.WaitGroup
	failures := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := r.Consume(ctx, "owner", "approval-1")
			switch {
			case err == nil && bytes.Equal(got, payload):
				granted.Add(1)
			case errors.Is(err, ErrResultConsumed), errors.Is(err, ErrResultUnavailable):
				// Both mean "no payload": the row was already deleted, or the reader
				// opened it before another reader won the conditional delete.
			default:
				failures <- errors.New("unexpected consume outcome")
			}
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	if got := granted.Load(); got != 1 {
		t.Fatalf("payload delivered %d times, want exactly once", got)
	}
	if _, err := r.Consume(ctx, "owner", "approval-1"); !errors.Is(err, ErrResultUnavailable) {
		t.Fatalf("consume after delivery error = %v, want unavailable", err)
	}
}

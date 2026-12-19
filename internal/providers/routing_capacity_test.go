package providers

import (
	"context"
	"errors"
	"testing"
	"time"

	"calango/internal/core"
	"calango/internal/harness"

	"github.com/IAPro-Community/IAPro-SDK/model"
)

// fakeProviderRepo is the smallest Repository the capacity router needs.
type fakeProviderRepo struct {
	accounts []core.ProviderAccount
}

func (r *fakeProviderRepo) InsertProviderAccount(context.Context, core.ProviderAccount) error {
	return nil
}

func (r *fakeProviderRepo) ListProviderAccounts(context.Context, string) ([]core.ProviderAccount, error) {
	return r.accounts, nil
}

func (r *fakeProviderRepo) GetProviderAccountByName(_ context.Context, _ string, kind, label string) (core.ProviderAccount, error) {
	for _, a := range r.accounts {
		if a.Kind == kind && a.Label == label {
			return a, nil
		}
	}
	return core.ProviderAccount{}, errors.New("account not found")
}

func (r *fakeProviderRepo) DeleteProviderAccount(context.Context, string, string) error { return nil }

// TestCapacityRoutingFailsClosedWithoutProvenCapacity checks the boundary of
// issue #113: without a proven observation and identity of the account, no
// capacity route exists and the run is refused instead of guessing a
// fallback account.
func TestCapacityRoutingFailsClosedWithoutProvenCapacity(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	primary := core.ProviderAccount{ID: "primary", OwnerID: "owner", Kind: core.ProviderKindCodex, Label: "work"}
	backup := core.ProviderAccount{ID: "backup", OwnerID: "owner", Kind: core.ProviderKindCodex, Label: "personal"}
	s := &Service{cfg: Config{
		Now:            func() time.Time { return now },
		Repo:           &fakeProviderRepo{accounts: []core.ProviderAccount{primary, backup}},
		CapacityOwner:  "owner",
		RoutingAllowed: true,
	}}
	s.capacity = newCapacityMonitor(s)
	// The account was observed only as unknown: no quota, no proof of
	// exhaustion and no proof of availability.
	s.capacity.entries[primary.ID] = &capacityEntry{
		adapter:  harness.QuotaAdapter{Codex: &harness.Codex{}},
		snapshot: model.UsageSnapshot{Status: model.UsageUnknown, Source: model.SourceNone},
	}

	agent := core.Agent{
		OwnerID:         "owner",
		CapacityRouting: true,
		Providers: []core.ProviderRef{
			{AccountID: primary.ID, Kind: core.ProviderKindCodex, Label: primary.Label, Model: "gpt-test"},
			{AccountID: backup.ID, Kind: core.ProviderKindCodex, Label: backup.Label, Model: "gpt-test"},
		},
	}
	ref, route, err := s.SelectCapacityRoute(context.Background(), agent, "run-1")
	if err == nil {
		t.Fatalf("unproven capacity admitted a route: ref=%+v route=%+v", ref, route)
	}
	if route != nil {
		t.Fatalf("route = %+v, want no route when the capacity is not proven", route)
	}
}

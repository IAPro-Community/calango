package vault

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"

	"calango/internal/core"
)

func TestRemoteConnectVaultCreateOnly(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	keys := testKeys(t, map[int]byte{1: 7})
	svc, err := NewService(repo, keys, "owner-1", &recordingAudit{}, time.Now, func(time.Time) (string, error) {
		return core.NewID(time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	rv, err := NewRemoteConnectVault(svc)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rv.Load(ctx); !errors.Is(err, remoteconnect.ErrIdentityMissing) {
		t.Fatalf("expected ErrIdentityMissing, got %v", err)
	}
	payload := []byte("synthetic-ed25519-identity-blob")
	if err := rv.Create(ctx, payload); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := rv.Load(ctx)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("Load got (%q, %v), want %q", got, err, payload)
	}
	if err := rv.Create(ctx, []byte("overwrite-attempt")); !errors.Is(err, remoteconnect.ErrIdentityExists) {
		t.Fatalf("expected ErrIdentityExists on second Create, got %v", err)
	}
	// Original payload must remain intact.
	got2, err := rv.Load(ctx)
	if err != nil || !bytes.Equal(got2, payload) {
		t.Fatalf("Load after rejected overwrite got (%q, %v)", got2, err)
	}
}

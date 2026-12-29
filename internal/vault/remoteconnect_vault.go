package vault

import (
	"context"
	"encoding/base64"
	"errors"
	"sync"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
)

const RemoteConnectIdentityKey = "remote_connect_identity_v1"

// RemoteConnectVault adapts Calango's encrypted envelope Vault to the
// create-only remoteconnect.IdentityVault port. The identity key never leaves
// the vault unencrypted and cannot be silently overwritten once created.
type RemoteConnectVault struct {
	svc *Service
	mu  sync.Mutex
}

var _ remoteconnect.IdentityVault = (*RemoteConnectVault)(nil)

// NewRemoteConnectVault wraps svc as a create-only Remote Connect identity vault.
func NewRemoteConnectVault(svc *Service) (*RemoteConnectVault, error) {
	if svc == nil {
		return nil, errors.New("vault: service is required")
	}
	return &RemoteConnectVault{svc: svc}, nil
}

// Load returns the enrolled identity payload or remoteconnect.ErrIdentityMissing.
func (v *RemoteConnectVault) Load(ctx context.Context) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	encoded, err := v.svc.reveal(ctx, RemoteConnectIdentityKey)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, remoteconnect.ErrIdentityMissing
		}
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 {
		return nil, errors.New("vault: corrupted remote connect identity")
	}
	return raw, nil
}

// Create stores payload once under AES-256-GCM envelope encryption. If an
// identity already exists, it fails closed with remoteconnect.ErrIdentityExists.
func (v *RemoteConnectVault) Create(ctx context.Context, payload []byte) error {
	if len(payload) == 0 {
		return errors.New("vault: empty remote connect identity")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := v.svc.repo.GetItem(ctx, v.svc.owner, RemoteConnectIdentityKey); err == nil {
		return remoteconnect.ErrIdentityExists
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err := v.svc.set(ctx, RemoteConnectIdentityKey, base64.StdEncoding.EncodeToString(payload))
	return err
}

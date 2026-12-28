// Package devices pairs clients to the node and authenticates their tokens. A
// pairing code is shown once, works once and expires after core.PairingCodeTTL. The
// device token is returned once and only its digest is stored. Revoking a device makes
// its next call fail. Every change is audited.
package devices

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"calango/internal/auth"
	"calango/internal/core"
)

// Repository is the persistence the service needs. *store.Store implements it.
type Repository interface {
	InsertPairingCode(ctx context.Context, digest string, pc core.PairingCode, ev core.AuditEvent) error
	RevokePendingPairingCodes(ctx context.Context, ev core.AuditEvent) (int64, error)
	PairDevice(ctx context.Context, digest string, at time.Time, d core.Device, ev core.AuditEvent) (core.Device, error)
	DeviceByDigest(ctx context.Context, digest string) (core.Device, error)
	TouchDevice(ctx context.Context, id string, at time.Time) error
	ListDevices(ctx context.Context, ownerID string) ([]core.Device, error)
	RevokeDevice(ctx context.Context, ownerID, id string, at time.Time, ev core.AuditEvent) error
}

// Service issues pairing codes, pairs devices and authenticates their tokens.
type Service struct {
	repo  Repository
	now   func() time.Time
	newID func(time.Time) (string, error)

	// pairMu serializes issuing and redeeming codes, so parallel guesses cannot pass the
	// failure limit. pairFailures lives in memory: a restart of the daemon clears it.
	pairMu       sync.Mutex
	pairFailures int
}

// NewService builds the service. now and newID are injected so time and ids are testable.
func NewService(repo Repository, now func() time.Time, newID func(time.Time) (string, error)) (*Service, error) {
	if repo == nil || now == nil || newID == nil {
		return nil, errors.New("devices service needs a repository, a clock and an id generator")
	}
	s := &Service{repo: repo, now: now, newID: newID}
	if err := s.revokePendingAtStartup(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

// revokePendingAtStartup invalidates codes issued by a previous daemon process. The
// in-memory guess counter resets with the process, so keeping old codes would also
// preserve a credential whose protection state was lost across restart.
func (s *Service) revokePendingAtStartup(ctx context.Context) error {
	at := s.now()
	ev, err := s.audit(at, "", "pairing_code.revoked", "pairing_code", map[string]any{"reason": "daemon_restart"})
	if err != nil {
		return err
	}
	ev.ActorKind = "system"
	if _, err := s.repo.RevokePendingPairingCodes(ctx, ev); err != nil {
		return fmt.Errorf("devices: revoke pairing codes at startup: %w", err)
	}
	return nil
}

// IssuedCode is a pairing code. Code is returned to the caller once and never stored.
type IssuedCode struct {
	Code      string
	Scope     core.DeviceScope
	ExpiresAt time.Time
}

// CreatePairingCode issues a single-use code for a device of the given scope. An empty
// scope means full. actorID is the device that asked, recorded in the audit log.
func (s *Service) CreatePairingCode(ctx context.Context, ownerID, actorID string, scope core.DeviceScope) (IssuedCode, error) {
	if scope == "" {
		scope = core.ScopeFull
	}
	if err := scope.Validate(); err != nil {
		return IssuedCode{}, err
	}
	code, err := core.NewPairingCode()
	if err != nil {
		return IssuedCode{}, err
	}
	// A revocation still owed must not take the code issued now with it.
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	at := s.now()
	if err := s.settleRevocation(ctx, at); err != nil {
		return IssuedCode{}, err
	}
	pc := core.PairingCode{OwnerID: ownerID, Scope: scope, ExpiresAt: at.Add(core.PairingCodeTTL)}
	ev, err := s.audit(at, actorID, "pairing_code.created", "pairing_code", map[string]any{"scope": string(scope)})
	if err != nil {
		return IssuedCode{}, err
	}
	if err := s.repo.InsertPairingCode(ctx, auth.Digest(code), pc, ev); err != nil {
		return IssuedCode{}, fmt.Errorf("store pairing code: %w", err)
	}
	return IssuedCode{Code: code, Scope: scope, ExpiresAt: pc.ExpiresAt}, nil
}

// Paired is the result of a successful pairing. Token is returned once.
type Paired struct {
	DeviceID string
	Token    string
	Scope    core.DeviceScope
}

// Pair exchanges a pairing code for a device token. Input is checked before the code
// is consumed, so a mistyped name or platform does not burn the code.
//
// core.PairingMaxFailures consecutive wrong codes, from any origin, revoke every pending
// code: the per-origin limit alone does not stop guesses spread over many addresses. The
// person issues a new code on the node. The rule comes from IAPro Nexus v1.0.1
// (AuthManager.ExchangeAccessCode); see ADR 0029.
func (s *Service) Pair(ctx context.Context, code, name, platform string) (Paired, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > core.MaxDeviceNameLength {
		return Paired{}, fmt.Errorf("%w: device_name must have 1 to %d characters", core.ErrInvalidInput, core.MaxDeviceNameLength)
	}
	if err := core.ValidatePlatform(platform); err != nil {
		return Paired{}, err
	}
	normalized := core.NormalizePairingCode(code)
	if !core.ValidPairingCode(normalized) {
		return Paired{}, fmt.Errorf("%w: pairing code is invalid, used or expired", core.ErrUnauthorized)
	}

	token, err := auth.NewDeviceToken()
	if err != nil {
		return Paired{}, err
	}
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	// Read under the lock: a code that expires while this call waits must not be accepted.
	at := s.now()
	if err := s.settleRevocation(ctx, at); err != nil {
		return Paired{}, err
	}
	id, err := s.newID(at)
	if err != nil {
		return Paired{}, fmt.Errorf("devices: device id: %w", err)
	}
	ev, err := s.audit(at, id, "device.paired", id, map[string]any{"platform": platform})
	if err != nil {
		return Paired{}, err
	}
	d := core.Device{
		ID:          id,
		Name:        name,
		Platform:    platform,
		TokenDigest: auth.Digest(token),
		CreatedAt:   at,
	}
	stored, err := s.repo.PairDevice(ctx, auth.Digest(normalized), at, d, ev)
	if errors.Is(err, core.ErrUnauthorized) {
		s.pairFailures++
		if guardErr := s.settleRevocation(ctx, at); guardErr != nil {
			return Paired{}, guardErr
		}
	}
	if err != nil {
		return Paired{}, fmt.Errorf("pair device: %w", err)
	}
	s.pairFailures = 0
	return Paired{DeviceID: stored.ID, Token: token, Scope: stored.Scope}, nil
}

// settleRevocation revokes the pending codes once the failure limit is reached. The caller
// holds pairMu. The count restarts only after the revocation and its audit event are stored
// together; until then no code is issued or redeemed, so a failed write cannot keep a
// pending code alive.
func (s *Service) settleRevocation(ctx context.Context, at time.Time) error {
	if s.pairFailures < core.PairingMaxFailures {
		return nil
	}
	ev, err := s.audit(at, "", "pairing_code.revoked", "pairing_code", map[string]any{"reason": "too_many_failures"})
	if err != nil {
		return err
	}
	ev.ActorKind = "system"
	if _, err := s.repo.RevokePendingPairingCodes(ctx, ev); err != nil {
		return fmt.Errorf("devices: %w", err)
	}
	s.pairFailures = 0
	return nil
}

// Authenticate returns the active device that owns token and records the access. An
// empty, unknown or revoked token is core.ErrUnauthorized.
func (s *Service) Authenticate(ctx context.Context, token string) (core.Device, error) {
	return s.authenticate(ctx, token, "")
}

// AuthenticateForOwner binds the token to the node's configured owner before
// recording access. A foreign device is indistinguishable from an unknown token.
func (s *Service) AuthenticateForOwner(ctx context.Context, ownerID, token string) (core.Device, error) {
	if ownerID == "" {
		return core.Device{}, core.ErrUnauthorized
	}
	return s.authenticate(ctx, token, ownerID)
}

// CheckTokenForOwner validates a device for the node owner without recording
// activity. Long-lived streams use it to enforce revocation without keeping
// an idle session alive.
func (s *Service) CheckTokenForOwner(ctx context.Context, ownerID, token string) (core.Device, error) {
	if ownerID == "" {
		return core.Device{}, core.ErrUnauthorized
	}
	return s.checkToken(ctx, token, ownerID)
}

func (s *Service) authenticate(ctx context.Context, token, ownerID string) (core.Device, error) {
	d, err := s.checkToken(ctx, token, ownerID)
	if err != nil {
		return core.Device{}, err
	}
	at := s.now()
	if err := s.repo.TouchDevice(ctx, d.ID, at); err != nil {
		return core.Device{}, err
	}
	d.LastSeenAt = at
	return d, nil
}

func (s *Service) checkToken(ctx context.Context, token, ownerID string) (core.Device, error) {
	if token == "" {
		return core.Device{}, fmt.Errorf("%w: missing token", core.ErrUnauthorized)
	}
	d, err := s.repo.DeviceByDigest(ctx, auth.Digest(token))
	if errors.Is(err, core.ErrNotFound) {
		return core.Device{}, fmt.Errorf("%w: unknown token", core.ErrUnauthorized)
	}
	if err != nil {
		return core.Device{}, fmt.Errorf("authenticate: %w", err)
	}
	if ownerID != "" && d.OwnerID != ownerID {
		return core.Device{}, core.ErrUnauthorized
	}
	if !d.Active() {
		return core.Device{}, fmt.Errorf("%w: device revoked", core.ErrUnauthorized)
	}
	return d, nil
}

// List returns the owner's devices, revoked ones included.
func (s *Service) List(ctx context.Context, ownerID string) ([]core.Device, error) {
	return s.repo.ListDevices(ctx, ownerID)
}

// Revoke disables a device of ownerID. actorID is the device that asked. Revoking a
// device twice is not an error; an unknown device is core.ErrNotFound.
func (s *Service) Revoke(ctx context.Context, ownerID, actorID, deviceID string) error {
	at := s.now()
	ev, err := s.audit(at, actorID, "device.revoked", deviceID, nil)
	if err != nil {
		return err
	}
	return s.repo.RevokeDevice(ctx, ownerID, deviceID, at, ev)
}

// RevokePlatform revokes every active device of ownerID paired from platform and returns
// how many it revoked. The daemon calls it at startup for "web": browser sessions live in
// memory, so after a restart no web device has a session left to use its token.
func (s *Service) RevokePlatform(ctx context.Context, ownerID, actorID, platform string) (int, error) {
	list, err := s.repo.ListDevices(ctx, ownerID)
	if err != nil {
		return 0, err
	}
	revoked := 0
	for _, d := range list {
		if d.Platform != platform || !d.Active() {
			continue
		}
		if err := s.Revoke(ctx, ownerID, actorID, d.ID); err != nil {
			return revoked, err
		}
		revoked++
	}
	return revoked, nil
}

func (s *Service) audit(at time.Time, actorID, action, subject string, facts map[string]any) (core.AuditEvent, error) {
	id, err := s.newID(at)
	if err != nil {
		return core.AuditEvent{}, fmt.Errorf("devices: audit id: %w", err)
	}
	return core.AuditEvent{
		ID:        id,
		At:        at,
		ActorKind: "device",
		ActorID:   actorID,
		Action:    action,
		Subject:   subject,
		Facts:     facts,
	}, nil
}

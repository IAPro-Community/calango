package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"

	"calango/internal/api"
	"calango/internal/config"
	"calango/internal/store"
	"calango/internal/vault"
)

// Provisioning is a separate local action. Only public enrollment material
// goes to stdout. A subsequent invocation never replaces an existing key.
func provisionRemoteIdentity(ctx context.Context, secrets *vault.Service, out io.Writer) error {
	v, err := vault.NewRemoteConnectVault(secrets)
	if err != nil {
		return err
	}
	id, err := remoteconnect.LoadIdentity(ctx, v)
	if errors.Is(err, remoteconnect.ErrIdentityMissing) {
		id, err = remoteconnect.ProvisionIdentity(ctx, v)
	}
	if err != nil {
		return err
	}
	enrollment, err := id.Enrollment()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(enrollment)
}

func startRemote(ctx context.Context, cfg config.Config, db *store.Store, secrets *vault.Service, apiCfg *api.Config) (func(), error) {
	v, err := vault.NewRemoteConnectVault(secrets)
	if err != nil {
		return nil, err
	}
	id, err := remoteconnect.LoadIdentity(ctx, v)
	if err != nil {
		return nil, err
	}
	registry, err := remoteconnect.NewRegistryClient(cfg.RemoteConnectOrigin, nil)
	if err != nil {
		return nil, err
	}
	if err = id.CheckEnrollment(ctx, registry); err != nil {
		return nil, err
	}
	enrollment, err := id.Enrollment()
	if err != nil {
		return nil, err
	}
	seq, err := db.RemoteConnectSequences()
	if err != nil {
		return nil, err
	}
	grants, err := db.RemoteConnectDeviceGrants()
	if err != nil {
		return nil, err
	}
	access, err := api.NewRemoteAccess(cfg.RemoteConnectOrigin, cfg.RemoteConnectEndpoint, enrollment.HostID, grants)
	if err != nil {
		return nil, err
	}
	ops, err := api.BuildRemoteConnectOperations(func(context.Context) (map[string]any, error) { return map[string]any{"status": "ok"}, nil }, access.Open)
	if err != nil {
		return nil, err
	}
	host, owner, err := api.ComposeRemoteConnect(cfg.RemoteConnectOrigin, id, grants, registry, seq, ops, access.RevokeSessions)
	if err != nil {
		return nil, err
	}
	apiCfg.RemoteConnect, apiCfg.RemoteConnectOwner, apiCfg.RemoteAccess = host, owner, access
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer access.Close()
		if err := host.Run(run, cfg.RemoteConnectEndpoint, nil); err != nil && run.Err() == nil {
			log.Print("remote connection unavailable")
		}
	}()
	return func() { access.Close(); cancel(); host.Deactivate(); <-done }, nil
}

package main

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"

	"calango/internal/config"
	"calango/internal/store"
)

func printPendingUsage(ctx context.Context, cfg config.Config, out io.Writer) error {
	pending, err := store.InspectPendingUsage(ctx, filepath.Join(cfg.DataDir, "calango.db"), localOwnerID)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Version  int                  `json:"version"`
		Attempts []store.PendingUsage `json:"attempts"`
	}{Version: 1, Attempts: pending})
}

package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"calango/internal/core"
	"calango/internal/vault"
)

// Exercise the actual SQLite repository and vault service, not an in-memory
// fake. Both the snapshot and restored database are closed before inspection.
func TestOfflineVaultSnapshotRestoreAndRewrap(t *testing.T) {
	ctx := context.Background()
	const owner = "backup-owner"
	const name = "backup-token"
	const secret = "synthetic-backup-secret-not-a-credential"

	oldKey := bytes.Repeat([]byte{0x11}, 32)
	newKey := bytes.Repeat([]byte{0x22}, 32)
	keys := func(entries map[int][]byte) vault.MasterKeys {
		t.Helper()
		k, err := vault.NewMasterKeys(entries)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	service := func(st *Store, k vault.MasterKeys) *vault.Service {
		t.Helper()
		svc, err := vault.NewService(st, k, owner, st, nil, core.NewID)
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}
	open := func(path string) *Store {
		t.Helper()
		st, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return st
	}
	closeDB := func(st *Store) {
		t.Helper()
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
	readOffline := func(path string) []byte {
		t.Helper()
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if _, err := os.Stat(path + suffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected SQLite sidecar %s after close: %v", suffix, err)
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(secret)) {
			t.Fatal("synthetic secret present as plaintext in SQLite file")
		}
		return data
	}
	originalPath := filepath.Join(t.TempDir(), "calango.db")
	original := open(originalPath)
	if _, err := service(original, keys(map[int][]byte{1: oldKey})).Set(ctx, name, secret); err != nil {
		t.Fatal(err)
	}
	before, err := original.GetItem(ctx, owner, name)
	if err != nil || before.KeyVersion != 1 {
		t.Fatalf("initial envelope version = %d, error = %v", before.KeyVersion, err)
	}
	closeDB(original)
	snapshot := readOffline(originalPath)

	restoredPath := filepath.Join(t.TempDir(), "calango.db")
	if err := os.WriteFile(restoredPath, snapshot, 0o600); err != nil {
		t.Fatal(err)
	}
	restored := open(restoredPath)
	wrong := service(restored, keys(map[int][]byte{1: newKey, 2: newKey}))
	if n, err := wrong.Rotate(ctx); n != 0 || !errors.Is(err, vault.ErrSealed) {
		t.Fatalf("wrong old key: rotated = %d, error = %v", n, err)
	}
	unchanged, err := restored.GetItem(ctx, owner, name)
	if err != nil || unchanged != before {
		t.Fatal("failed recovery changed the stored envelope")
	}
	rotating := service(restored, keys(map[int][]byte{1: oldKey, 2: newKey}))
	if n, err := rotating.Rotate(ctx); n != 1 || err != nil {
		t.Fatalf("rewrap: rotated = %d, error = %v", n, err)
	}
	after, err := restored.GetItem(ctx, owner, name)
	if err != nil || after.KeyVersion != 2 || after.Ciphertext == before.Ciphertext ||
		!after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("rewrap did not preserve metadata or update the key version")
	}
	closeDB(restored)
	_ = readOffline(restoredPath)

	reopened := open(restoredPath)
	current := service(reopened, keys(map[int][]byte{2: newKey}))
	if got, err := current.Reveal(ctx, name); err != nil || got != secret {
		t.Fatal("current key did not recover the synthetic secret after restart")
	}
	if n, err := current.Rotate(ctx); n != 0 || err != nil {
		t.Fatalf("repeat rotation: rotated = %d, error = %v", n, err)
	}
	verified, err := reopened.VerifyAudit(ctx)
	if err != nil || verified.FirstBreak != nil || verified.EntriesChecked != 3 {
		t.Fatalf("audit verification = %+v, error = %v", verified, err)
	}
	closeDB(reopened)
	_ = readOffline(restoredPath)
	if !bytes.Equal(readOffline(originalPath), snapshot) {
		t.Fatal("restore modified the original offline snapshot")
	}
}

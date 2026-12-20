# Backup and restore — local Calango node

## Scope and safety

The `CALANGO_DATA_DIR` contains `calango.db`, provider account homes, Maestro installations/configuration, imported skills (`skills/`) and workspace files. It contains private conversations and other user data. Back it up only to encrypted, access-controlled storage.

**Stop the Calango desktop app and daemon before copying or restoring.** SQLite uses WAL; copying a live data directory can omit committed writes. This runbook uses an offline whole-directory snapshot. Keep the archive outside the data directory.

`CALANGO_DATA_DIR` overrides the default `os.UserConfigDir()/calango`:

- Linux: `${XDG_CONFIG_HOME:-$HOME/.config}/calango`
- macOS: `$HOME/Library/Application Support/calango`
- Windows: `%APPDATA%\calango`

The database alone is not enough to recover secrets. Desktop master keys live in the OS keyring; restore the same OS account/keyring. If `CALANGO_VAULT_KEY_FILE` or `CALANGO_VAULT_KEY` is used, preserve that key source separately in encrypted storage and restore the same key version. Never put a plaintext key in the archive. Calango does not back up the person's `~/.codex` login.

## Create a backup

1. Close Calango and confirm its daemon process has exited.
2. Set `DATA_DIR` to the actual `CALANGO_DATA_DIR` (or its platform default), and set `BACKUP` to an encrypted-storage location outside `DATA_DIR`.
3. Archive the whole directory; verify the archive can be listed.

Linux example:

```sh
if [ -n "${CALANGO_DATA_DIR:-}" ]; then
  DATA_DIR="$CALANGO_DATA_DIR"
elif [ -n "${XDG_CONFIG_HOME:-}" ]; then
  DATA_DIR="$XDG_CONFIG_HOME/calango"
else
  DATA_DIR="$HOME/.config/calango"
fi
BACKUP="/secure-backups/calango-$(date -u +%Y%m%dT%H%M%SZ).tar"
tar -C "$DATA_DIR" -cf "$BACKUP" .
tar -tf "$BACKUP" >/dev/null
```

macOS example: set `DATA_DIR` to `${CALANGO_DATA_DIR:-$HOME/Library/Application Support/calango}`, then use the same `tar -C "$DATA_DIR" -cf "$BACKUP" .` and `tar -tf` commands.

Windows PowerShell example:

```powershell
$DataDir = if ($env:CALANGO_DATA_DIR) { $env:CALANGO_DATA_DIR } else { Join-Path $env:APPDATA 'calango' }
$Backup = Join-Path $env:USERPROFILE 'secure-backups\calango-before-upgrade.tar'
New-Item -ItemType Directory -Force (Split-Path $Backup) | Out-Null
tar.exe -c -f $Backup -C $DataDir .
tar.exe -t -f $Backup | Out-Null
```

Store the matching vault key source with the backup using a separate encrypted secret store. A successful archive listing does not prove the key is recoverable; document and test that separately for the deployment.

## Restore and roll back an application update

1. Stop Calango completely. Preserve the current data directory under a new name; do not merge it with the backup.
2. Create a clean `CALANGO_DATA_DIR` and extract the complete archive into it.
3. Restore the matching vault key source and environment configuration before starting Calango.
4. For a failed application update, restore the **pre-update** data directory and its key source before launching the previous binary. Never run an older binary against a database already migrated by a newer binary; migrations have no down path.
5. Start Calango and confirm startup, `/healthz`, and the expected records. Keep the failed directory and backup until recovery is confirmed.

Example extraction after stopping the app and moving the existing directory aside:

```sh
mkdir -m 700 "$DATA_DIR"
tar -C "$DATA_DIR" -xf "$BACKUP"
```

## Verification boundary

`internal/store/backup_restore_test.go` creates a database at the previous migration version, snapshots it while closed, applies the pending migration, restores the snapshot, and verifies the record survives when the current binary reapplies that migration. It does **not** execute a previous released binary or validate a real OS keyring backup. Those platform-specific rollback checks remain release gates.

### Encrypted vault snapshot fixture

`TestOfflineVaultSnapshotRestoreAndRewrap` exercises the SQLite store and the vault service together: an offline snapshot containing a synthetic encrypted value, restoration into a separate directory, rejection of an incorrect historical key, rewrap to the current key, reopening without the historical key, audit-chain verification and a check for plaintext in the closed database files. This is a regression test with synthetic in-memory master keys, not a claim of native OS keyring recovery or cross-release binary compatibility. The previous-release binary and native keyring remain manual acceptance gates (#63).

### Real-binary offline restore and rollback

`npm run backup:restore:test` runs two actual Linux daemon binaries in temporary homes, with separate synthetic key files outside the archived data directory. It requires Node >=22.12 (the npm command enables `node:sqlite`) and `tar`. It never opens the person's database, keyring or CLI account. The daemon's executable search path is an empty private directory, preventing background CLI/npm discovery.

Build a historical binary and the current binary, then run:

```sh
LAB="$(mktemp -d)"
git worktree add --detach "$LAB/previous-source" 49f70e70b439269e413a3481cd7becf56fab5ced
CGO_ENABLED=0 GOWORK=off go -C "$LAB/previous-source" build -o "$LAB/previous" ./cmd/calango
CGO_ENABLED=0 GOWORK=off go build -o "$LAB/current" ./cmd/calango
npm run backup:restore:test -- \
  --previous-binary "$LAB/previous" \
  --current-binary "$LAB/current" \
  --summary "$LAB/restore.md"
git worktree remove "$LAB/previous-source"
```

The output includes binary SHA256 fingerprints and a Markdown result summary. The previous binary must have a genuinely older schema; passing the same binary twice or two binaries with no pending migration does not satisfy this check. A packaged daemon may be supplied instead of the freshly built current binary.

The normal CI `go` job builds the pinned previous source and the current checkout, then runs this same smoke and writes its result to the job summary. That job is required by `quality-gate`: a backup regression blocks integration rather than becoming an optional/unchecked diagnostic. Existing Go/race checks, permissions and gates are unchanged.

The script creates a vault item and an extra workspace file, stops the old daemon, checks for outstanding SQLite sidecars and creates an offline whole-directory archive **before** SQLite inspection. A read-only SQLite inspection can itself create empty WAL/SHM sidecars, so it must not precede this snapshot check.

It then verifies current-binary migration with unchanged historical migration identities, exact recovery of the original local API token from the vault, retained vault metadata and workspace file, unauthenticated API refusal, startup key rotation, reopening with only the current configured key, wrong-key refusal and successful recovery afterwards. Rollback uses a new extraction of the original pre-update archive; the previous binary is never opened against the upgraded database. The original archive must remain byte-identical and daemon logs must exclude the synthetic secrets.

Initial explicit-key laboratory case: previous published commit `49f70e7` (schema18), daemon extracted from the `f4f16e6` candidate `.deb` (schema19), then rollback to schema18;30 checks passed. Binary fingerprints remain tied to those inputs, not a newer build. Exact plaintext recovery uses the real encrypted local API token; the arbitrary vault item's metadata is checked separately because HTTP does not reveal its value.

The remaining native-keyring criterion was subsequently exercised with real GNOME Secret Service in independent disposable D-Bus/HOME/XDG sessions: four scenarios for the previous-source/current-package pair and four for the two previously delivered `.deb` daemons. Missing keyring was refused; restoring its separate encrypted store recovered the original token and allowed rollback. No personal keyring, explicit replacement vault key or real provider credentials were used. Issue63 was closed after review of its criteria and origin28; see https://github.com/IAPro-Community/calango/issues/63. This does not close Windows/macOS keyring acceptance55 or personal Linux acceptance285, certify COSMIC, or invent a signed previous release.

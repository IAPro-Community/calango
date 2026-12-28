# Deployment — Calango on your VPS

Status: design. On 2026-11-25, the site and node images built and passed `/healthz` over a user-defined Docker bridge. The node database persisted in a named volume across container recreation. This smoke does not validate the Caddy/TLS Compose deployment, VPS security, or backup/restore.

## Evidence boundary

A clean-install acceptance for the official VPS image (#72) requires pulling the published registry image by immutable digest (`ghcr.io/...@sha256:...`) on the authorized reference server. A locally built/tagged image, CI image, or image loaded from a local Docker cache is useful development evidence, but is not clean-install or publication evidence for #72. The Web pilot gate #188 needs its own deployed-node evidence. The Linux desktop gate #285 needs its `.deb`/AppImage candidate evidence; a local Docker image cannot satisfy either gate.

## Model

```
Person's VPS                           clients
┌──────────────────────────┐          ┌─────────────┐
│ docker: calango          │◄──TLS────│ desktop     │
│  - core, routines        │          │ iOS         │
│  - browser (chromium)    │          │ Android     │
│  - data (SQLite in vol)  │          │ web         │
└──────────────────────────┘          └─────────────┘
```

The server is the only place where the agent runs, stores data and executes routines. Clients are remote controls: they do not run the agent; they only show state and send commands. That is why the agent stays alive when the laptop is off, and the phone works from anywhere.

It also works with the server on the computer itself (local mode). Same binary; only the address changes.

## Pairing

1. The person starts the container on the VPS.
2. The server shows a single-use pairing code (QR or text), valid for a few minutes.
3. The app reads the code, exchanges it for a device token and stores the token in the system keychain.
4. Each device can be revoked separately.

## Secure access (required)

- **Never expose the port in plain text.** Everything goes through TLS, via a reverse proxy (Caddy or Traefik with automatic certificates) or over a private network.
- **Behind a reverse proxy**, set `CALANGO_TRUSTED_PROXIES` to the proxy's address. Without it, every client behind the proxy shares one pairing rate-limit bucket.
- **Alternative without a public port**: a private network (Tailscale or WireGuard). Recommended as the default for anyone who does not want to expose the VPS.
- No administrator password and no default credentials: the first access is a single-use code issued on the server. See "First access" below.
- Device tokens with scope and expiry; immediate revocation.
- Secrets (model keys, connector tokens) encrypted at rest, with the key kept outside the data volume.

## One-line VPS install

`deploy/install.sh` (POSIX `sh`) installs the official image behind Caddy on a Linux VPS that already has Docker Engine and the Compose v2 plugin. It does not install Docker and runs no third-party script.

```sh
curl -fsSL https://raw.githubusercontent.com/IAPro-Community/calango/vX.Y.Z/deploy/install.sh -o install.sh
less install.sh
sudo sh install.sh --domain calango.example.com --version vX.Y.Z
```

Both image variants include the Web client when built through the release workflow. The
VPS installer leaves it disabled by default. For an authorized pilot instance, add
`--enable-web` to the install command and open `https://<domain>/web/` through Caddy.
Reinstalling without a Web flag retains the setting; `--disable-web` returns to API-only
without deleting data. The installer checks the Web asset via local HTTPS; a healthy daemon
alone is not evidence that Web is serving. `--tls-internal` is for tests/private networks, not
a public pilot with a browser-trusted certificate. Do not map different participants to the
same node; this flag does not create isolated pilot instances.

By default the installer uses the `maestro` image variant (`ghcr.io/iapro-community/calango:X.Y.Z-maestro`), which carries Node.js and npm so the Orquestrador Maestro installs and updates itself as `SPECS/modules/maestro.md` promises. `--variant minimal` uses `X.Y.Z` instead, without Node.js; see "Image variants" below.

Piping also works (`curl -fsSL …/install.sh | sudo sh -s -- --domain … --version …`); the whole script runs inside `main`, so a truncated download executes nothing. Fetch the script from the same tag as the image.

What it does, in order:

1. Checks root, `docker`, the daemon and `docker compose`.
2. Creates `/opt/calango` (`--dir`), mode `0750`.
3. Creates the vault key once: `secrets/vault.key`, base64 of 32 random bytes, owner UID/GID 65532 (the image's `nonroot`), mode `0400`, in a `0700` directory. The key is never printed or logged. If the key is missing but the data volume exists, the installer stops instead of creating a new key that cannot open the stored secrets.
4. Pulls the image of the chosen variant and pins it by digest (`CALANGO_IMAGE=ghcr.io/iapro-community/calango@sha256:…` in `.env`; the human tag is kept in `CALANGO_SOURCE_IMAGE` and the variant in `CALANGO_VARIANT`).
5. Writes `.env`, `docker-compose.yml` and `Caddyfile` (generated by the script; `deploy/docker-compose.yml` and `deploy/Caddyfile` are byte-identical copies and CI fails on drift).
6. Runs `docker compose up -d`, waits for `calango healthcheck`, then checks `https://<domain>/healthz` through Caddy with `curl --resolve` (a warning, not an error, while DNS or the certificate is pending).
7. Prints how to read the local token without logging it: `sudo docker compose -f /opt/calango/docker-compose.yml exec calango calango print-token`, and, when the image declares the command (`LABEL calango.pairing-code=1`), how to issue the first pairing code with `calango pairing-code`.

Re-running is idempotent: the key, the volumes and therefore the token stay; configuration and image are rewritten. `--version` upgrades and keeps the recorded variant; `--variant` requires `--version` (or `--image`), because it changes the tag. The Maestro installation lives in the data volume (`/data/maestro`), so upgrades, restarts and switching variants keep it. `--uninstall` removes the containers and network and keeps volumes, key and configuration; `--uninstall --purge` also deletes volumes, key and the directory, after typing `APAGAR` or with `--yes`. `--tls-internal` uses Caddy's internal CA for tests and LANs; `--image` and `--no-pull` use a local or mirrored image; `--subnet` changes the Compose subnet if `172.30.117.0/24` is taken.

Compose layout:

- `data-init` (`busybox:1.37`, no network) runs `chown 65532:65532 /data` on the named volume and exits. This covers images built before the Dockerfile itself prepared `/data` (PR #154) and is a no-op afterwards.
- `calango`: no published port, only `expose: 7317` on the Compose network. `CALANGO_DATA_DIR=/data`, `CALANGO_VAULT_KEY_FILE=/run/secrets/calango_vault_key` (a Compose file secret; outside Swarm it is a bind mount, so the host file's owner and mode apply), `CALANGO_TRUSTED_PROXIES` set to the Compose subnet (only Caddy and the node are on it). `cap_drop: ALL`, `no-new-privileges`. The health check runs `calango healthcheck`, a subcommand that queries the daemon's loopback `/healthz` because the distroless image has no shell or curl.
- `proxy` (`caddy:2.10`): ports 80, 443 and 443/udp; starts after the node is healthy; automatic HTTPS for `CALANGO_DOMAIN` (`CALANGO_TLS=acme`) or `tls internal` (`CALANGO_TLS=internal`). Health check on Caddy's admin endpoint inside the container.

Manual use without the installer: put `.env` (`CALANGO_IMAGE`, `CALANGO_DOMAIN`, optionally `CALANGO_SUBNET`, `CALANGO_TLS`) and `secrets/vault.key` (owner 65532, mode 0400) next to `deploy/docker-compose.yml` and `deploy/Caddyfile`, then `docker compose up -d`.

Back up `secrets/vault.key` encrypted and off the VPS, separately from the data volume; see [BACKUP_RESTORE.md](BACKUP_RESTORE.md). `deploy/backup.sh` stops the node, archives or restores the data volume, and starts it again; a restore the node cannot open is undone. `deploy/test/vps-node-e2e.sh` covers it.

### Image variants

`deploy/Dockerfile.node` has two targets built from the same Go binary:

| Variant | Target / tag | Base | Size amd64 (unpacked / compressed) | Maestro |
|---|---|---|---|---|
| `maestro` (installer default) | `--target maestro` / `X.Y.Z-maestro` | `node:24-bookworm-slim` (Node.js 24 LTS, npm 11), yarn and corepack removed; Codex CLI | ≈ 684 MB / 284 MB | installs on first start, updates daily |
| `minimal` | default target / `X.Y.Z` | `gcr.io/distroless/static-debian12:nonroot` | ≈ 25 MB / 6 MB | does not install: the daemon logs `maestro automatic update failed` once a day |

Both run as uid/gid 65532 with `/data` owned by it, so the same Compose file, data volume and vault key serve either one.

Why the default is `maestro`: the Maestro module is on by default (`auto_update`, D6) and `internal/maestro` runs `npm view`, `npm install --prefix` and the Maestro CLI (`engines.node >= 20.19`). Without Node.js the product does not do what the spec says. Why not distroless for it: `orquestrador-maestro verify` runs `bash scripts/verify-install.sh` (grep, sed, find, tr, wc), the CLI's shebang needs `/usr/bin/env`, and npm runs allowed dependency install scripts through `/bin/sh`. Adding a shell and coreutils to distroless gives up what made it small, so the variant uses Debian slim and accepts a shell in the image. The Codex CLI is not needed for `install --only codex` or `verify` (they only write and check files). It is in the image for another reason: only CLI accounts receive tools, and so can ask for an approval (ADR 0030). `deploy/test/codex-node-e2e.sh` runs the real CLI and daemon against a fake OpenAI API with no network.

The node runs as non-root, so `ORQUESTRADOR_ALLOW_ROOT_INSTALL` is never needed. npm 11 writes a compile cache under `/tmp/node-compile-cache` in the container layer (disposable); everything else Maestro writes stays in `/data/maestro` (ADR 0014).

Validation (issue #79): `deploy/test/maestro-vps-e2e.sh IMAGE` runs the real installer against the host Docker (installer in a `docker:29-dind` container with the socket, a temporary `--dir`, `--tls-internal`) and calls the API through Caddy. Phase A uses the real npm registry: new data volume → Maestro 1.1.1 installed automatically with `auto_update: true`, audited; `POST /v1/maestro/update` with nothing newer keeps it; restart and re-install keep it without reinstalling; `docker diff` shows nothing outside `/data`. Phase B puts `deploy/test/fake-npm-registry.mjs` behind the name `registry.npmjs.org` on the Compose network only (test CA through `NODE_EXTRA_CA_CERTS`), adding 1.1.2 (1.1.1 repacked) and 1.1.3 (verify forced to fail): opt-out keeps 1.1.1 and only reports `update_available`; manual update installs 1.1.2 with verify; rollback returns to 1.1.1 and verify passes; a release that fails verify never replaces the active one (audit `verify_failed`, HTTP 500 on manual update). Run on 2026-11-25 (amd64): 18/18 checks passed. It needs the Maestro query fix from PR #159.

### Image publication

`.github/workflows/release-image.yml` publishes `ghcr.io/iapro-community/calango:X.Y.Z` (minimal) and `:X.Y.Z-maestro` for `linux/amd64` and `linux/arm64`, only from a `vX.Y.Z` tag push or a `workflow_dispatch` naming an existing tag. Each architecture builds natively (`ubuntu-latest` and `ubuntu-24.04-arm`) and is pushed by digest with BuildKit provenance (`mode=max`) and SBOM; a final job per variant creates the multi-arch index with OCI annotations (title, AGPL-3.0-only, source, revision, version), refuses to overwrite an existing version, and adds a signed GitHub build-provenance attestation (`gh attestation verify oci://ghcr.io/iapro-community/calango@sha256:… --repo IAPro-Community/calango`). There is no `latest` tag. It uses only `GITHUB_TOKEN` with `packages: write`. The package's visibility must be set to public by a maintainer after the first publication.

Pull requests do not publish: `ci.yml` builds the image on amd64 (`node-image`) and natively on arm64 (`node-image-arm64`, with a `/healthz` run), builds the `maestro` variant on both architectures (`node-image-maestro`: Node ≥ 20.19, uid 65532, licenses, `/healthz` and the automatic Maestro install from npm; the amd64 leg also runs `deploy/test/maestro-vps-e2e.sh`), and `vps-installer` runs shellcheck, the drift check, and a clean install, reinstall, uninstall and purge on the runner.

### First access

There is no administrator password (ADR 0029). Whoever controls the server issues a single-use code, valid for 5 minutes, and types it on the new device:

```sh
sudo docker compose -f /opt/calango/docker-compose.yml exec calango calango pairing-code --scope read
```

Images without `LABEL calango.pairing-code=1` predate the command; upgrade before using it. `--scope` is required: `full` (everything, needed to talk to agents), `approve_only` or `read`. Codes are never issued without authentication over the network, and never logged. Ten consecutive wrong codes, from any origin, revoke the pending ones; issue another on the server. Losing every device is recovered the same way.

## Push notifications (mobile)

A self-hosted server cannot talk directly to APNs (iOS) or FCM (Android) without Apple and Google credentials. Proposal: a small **push relay**, hosted by us, which receives a notice from the person's server and forwards it to their phone. The relay sees no content: it only sends "there is news", and the app fetches the content from the person's server. This is also a monetization point (see [MONETIZATION.md](MONETIZATION.md)).

## Updates

- Versioned image (`ghcr.io/iapro-community/calango:<version>`, pinned by digest by the installer). Updating means re-running the installer with `--version` (or changing the tag and restarting).
- Database migrations run at startup and have no down-migrations. Take an offline snapshot before upgrading.
- The local-node backup procedure, vault-key requirements and restore-before-rollback policy are in [BACKUP_RESTORE.md](BACKUP_RESTORE.md). Docker volume backup/restore remains unvalidated.

## Managed hosting (paid option)

For those who do not want to run a VPS, offer the same server hosted by us, with the same APIs. This corresponds to the Pro/Team plan in [MONETIZATION.md](MONETIZATION.md). The self-hosted version remains available, so the product does not depend on us to exist.

## Files

- `deploy/Dockerfile.node`: Go build stage plus two final targets, `minimal` (default, distroless) and `maestro` (Node.js + npm); non-root user. Site: `Dockerfile` at the root, nginx non-root.
- `deploy/test/maestro-vps-e2e.sh` and `deploy/test/fake-npm-registry.mjs`: end-to-end Maestro validation on the VPS layout (test only).
- `deploy/docker-compose.yml`: example with a data volume and a TLS proxy.

## Container smoke validation

The commands below intentionally build `calango-site:smoke` and `calango-node:smoke` locally. They prove only the disposable local smoke described here and cannot satisfy the official clean-install gate (#72) or the Web pilot gate (#188). The desktop gate #285 is evaluated from its Linux package candidate, never from this Docker smoke.

The site and node images were built and run on a disposable bridge network. The node image defaults `CALANGO_DATA_DIR` to `/data`; its directory is owned by UID/GID 65532 for the `nonroot` user. Named volumes preserve this ownership on first mount. Bind-mounted host directories must also be writable by UID/GID 65532.

Reproduce the smoke with Docker Engine:

```sh
docker build -t calango-site:smoke .
docker build -f deploy/Dockerfile.node -t calango-node:smoke .
docker network create --driver bridge calango-smoke
docker volume create calango-smoke-data
umask 077
printf 'CALANGO_VAULT_KEY=%s\n' "$(openssl rand -base64 32 | tr -d '\n')" > /tmp/calango-smoke.env
docker run -d --name calango-smoke-node --network calango-smoke \
  -p 127.0.0.1:17317:7317 -v calango-smoke-data:/data \
  --env-file /tmp/calango-smoke.env calango-node:smoke
docker run -d --name calango-smoke-site --network calango-smoke \
  -p 127.0.0.1:18088:8080 calango-site:smoke
curl --fail http://127.0.0.1:18088/healthz
curl --fail http://127.0.0.1:17317/healthz
docker rm -f calango-smoke-node
docker run -d --name calango-smoke-node --network calango-smoke \
  -p 127.0.0.1:17317:7317 -v calango-smoke-data:/data \
  --env-file /tmp/calango-smoke.env calango-node:smoke
curl --fail http://127.0.0.1:17317/healthz
docker rm -f calango-smoke-node calango-smoke-site
docker volume rm calango-smoke-data
docker network rm calango-smoke
rm -f /tmp/calango-smoke.env
```

The vault key must decode to 32 bytes; use a disposable key only. This manual smoke does not exercise `deploy/docker-compose.yml`, Caddy/TLS, or a public VPS.

## Pending

- Local pairing and device-token APIs are implemented; QR/mobile flows remain pending (phases 2–3).
- Push relay: to be defined.
- Browser in the container (chromium) requires a larger image; evaluate a separate image.

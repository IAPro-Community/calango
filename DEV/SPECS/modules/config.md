# Process configuration

## Goal

Load environment configuration in a single package and reject invalid values before starting the server or background tasks.

## Current contract

| Variable | Default | Validation |
|---|---|---|
| `CALANGO_ADDR` | `127.0.0.1:7317` | `host:port` address; host required; numeric port from 1 to 65535. Use `0.0.0.0` only when the node must accept network connections, such as in the container behind a TLS proxy. |
| `CALANGO_VAULT_KEY` | unset | Vault master key: base64 of 32 bytes, for hosts without an OS keyring. Mutually exclusive with `CALANGO_VAULT_KEY_FILE`. Secret: never logged; errors do not echo it. |
| `CALANGO_VAULT_KEY_FILE` | unset | Path to a file with the same base64 key (for example a Docker secret kept outside the data volume). Mutually exclusive with `CALANGO_VAULT_KEY`. |
| `CALANGO_VAULT_KEY_VERSION` | `1` | Version of the current explicit key (`CALANGO_VAULT_KEY` or `_FILE`). Integer ≥ 1. Above 1 needs an explicit current key; the OS keyring stays at version 1. See the ADR 0012 amendment. |
| `CALANGO_VAULT_KEY_PREVIOUS` | unset | Old master key during rotation: base64 of 32 bytes. Needs an explicit current key and version ≥ 2. Mutually exclusive with `CALANGO_VAULT_KEY_PREVIOUS_FILE`. Remove after the rewrap is logged. Secret: never logged; errors do not echo it. |
| `CALANGO_VAULT_KEY_PREVIOUS_FILE` | unset | Path to a file with the same old key. Mutually exclusive with `CALANGO_VAULT_KEY_PREVIOUS`. |
| `CALANGO_SKILL_DIRS` | `claude=~/.claude/skills` and `codex=$CODEX_HOME/skills` (`CODEX_HOME` defaults to `~/.codex`) | Only directories scanned for skills (`SPECS/modules/skills.md`). Entries `origin=path` separated by the OS path list separator (`:` on Unix, `;` on Windows); origin is `claude`, `codex` or `project`; paths absolute; duplicates dropped; at most 32. Set, even empty, it replaces the defaults; empty disables discovery. No home directory means no defaults. |
| `CALANGO_TRUSTED_PROXIES` | unset | Comma-separated IP addresses or CIDR ranges of reverse proxies. When the TCP peer is listed, the `/v1/pair` limit uses the right-most `X-Forwarded-For` entry that is not a listed proxy. Empty trusts none. Malformed entries fail startup; errors name the variable only. |
| `CALANGO_CAPACITY_INTERVAL` | unset (disabled) | Opt-in quota monitor for dedicated Codex profiles only; duration 30s–1h, also defines the maximum snapshot TTL. Requires exclusive profile use. |
| `CALANGO_CAPACITY_ROUTING_ALLOWED` | unset (false) | Explicit operator opt-in for dedicated profiles, provider terms and verified zero-marginal-cost tariffs; requires capacity interval and tariff file. |
| `CALANGO_PRICE_TABLE_FILE` | unset | Absolute path to a versioned JSON tariff file in USD micros per million tokens. Invalid configured files stop daemon startup; `print-token` ignores tariff configuration. Unlisted account/model combinations remain unknown. See below. |
| `CALANGO_LICENSE_FILE` | `<CALANGO_DATA_DIR>/calango.license` | Absolute path to the signed license token. Missing or invalid license means the Free plan; it never stops the node. See `licensing-billing.md`. |
| `CALANGO_LICENSE_PUBLIC_KEY` | unset | Base64 Ed25519 public key (32 bytes) that verifies licenses in builds without an embedded key; ignored when the build embeds one. Public, not a secret. A malformed value fails startup. |
| `CALANGO_ANTHROPIC_BASE_URL` | unset (production API) | Overrides the Anthropic API origin. Only a loopback host is accepted (`localhost`, `127.0.0.0/8`, `::1`) with `http` or `https`, so a local stand-in can answer the provider protocol without pointing the node at a third party. Any other host fails startup. Daemon only; `print-token` ignores it. |

`internal/config.Load` is the only point that reads `CALANGO_*` variables. New variables must come here with a default, validation, usage and documentation. Secrets must not be placed in environment variables when the system vault is supported. The one exception is the VPS vault master key (`CALANGO_VAULT_KEY`, `CALANGO_VAULT_KEY_FILE`, and the `_VERSION`, `_PREVIOUS` and `_PREVIOUS_FILE` variables during rotation), because a VPS has no OS vault (ADR 0012).

## Invariants

- The default listens only on loopback.
- Invalid configuration ends the process with an error before the scheduler starts.
- A public address is opt-in and must be protected by the topology documented in `DEV/DEPLOYMENT.md`.
- Errors do not print credential values. `Config` can hold the vault master key; never print or log a `Config`.

## Verification

- Unit tests cover the default, an explicit address, invalid formats/ports, the vault key settings (mutually exclusive sources) and the license file/public key settings.
- `go test ./...` and `go vet ./...` run in CI.

## Price table (#60)

The optional file contains no credentials. Synthetic example, **not a real price**:

```json
{"version":"example-not-a-real-price","currency":"USD","models":{"anthropic/default/example-model":{"input_per_million":1000000,"output_per_million":2000000}}}
```

The key uses the exact provider/account identifier followed by the model sent to the gateway. No tariff fallback across accounts or providers. Values are integers in USD micros per million tokens. Both are required; zero is valid only when explicitly configured. Without a file or matching entry, cost remains unknown. Changes require restart and a new table version; historical prices are not recomputed. Configured price multiplied by measured tokens does not prove actual provider billing, especially for subscriptions, caches and discounts; do not configure a tariff without validating the account's billing mode. Real-cost acceptance remains open in #60.

The tariff must be a regular file (at most 1 MiB); duplicate JSON keys are rejected. The operator must keep the configured path under trusted control.

## Capacity monitor (#130)

Enable in an acceptance environment using `CALANGO_CAPACITY_INTERVAL=5m`. Do not enable for homes used by other processes or share credentials. The daemon queries only dedicated Codex profiles with local identity and attribution confirmed by the SDK protocol. The probe uses app-server and does not start a conversation. Auth without verifiable metadata remains UNKNOWN; Anthropic API and default Codex are UNSUPPORTED. The projection is read-only, does not grant financial authorization and does not enable automatic switching. Refresh respects TTL and backoff; UI reads the daemon snapshot. Restart discards quota evidence. Identity, app-server version and out-of-process locking acceptance remain pending.

## Capacity routing (#131)

The experimental mode requires explicit operator authorization (`CALANGO_CAPACITY_ROUTING_ALLOWED=true`), confirmation of provider terms and account billing mode, a versioned tariff table and per-agent opt-in (`capacity_routing`). Default configuration retains existing explicit fallback. Automatic switching requires dedicated Codex, the same model confirmed by the snapshot, current quota, verified identity and explicitly zero marginal tariff. Do not infer zero tariff from subscription or quota; do not use routing to circumvent provider restrictions. Missing evidence stops dispatch. No cross-account continuation or retry after dispatch. The SQLite reservation persists through ledger recording; it is renewed while the run is active. Failed renewal cancels dispatch and retains the fence. Ambiguous failures and failed ledger writes retain the reservation and require reconciliation; no takeover by TTL alone.

When routing is enabled globally, dedicated accounts (including aliases of the same physical identity) are serialized against probes and other runs even for agents without automatic switching. Ordinary turns wait for an active lease until cancellation; strict routing fails closed. This is deliberate: allowing non-routing turns to bypass fencing would invalidate capacity observations and exclusive admission. A disabled global routing flag does not enable durable admission. Process-tree quiescence, operational crash recovery, coordination across products/processes, and real providers remain acceptance gates. Do not enable in production before gates #113/#201. See [capacity acceptance and reconciliation](../../CAPACITY_ACCEPTANCE.md).

A fallback tariff entry must contain `account_identity_sha256` (lowercase hexadecimal SHA-256 of the external account identifier verified by the operator, not the token). Tariffs lacking a matching binding never authorize automatic fallback. The operator must confirm zero marginal billing and contractual permission; do not infer from subscription. Credential or model changes invalidate previous observations.

The SDK owns physical-account keys, managed lease renewal and wait, exact model evidence, primary assessment, quota authentication and RPC protocol, and tariff validation. Calango supplies its SQLite CAS, authorized credential reader, maintenance lock, command factory, policy and ledger outcome; it does not duplicate the shared algorithms. The operational reconciliation procedure still requires independent proof that the prior process tree is quiescent.

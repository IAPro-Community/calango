# ADR 0028 — Administrator password on the VPS node: only to issue a pairing code

Status: proposed · 2026-12-18 · design for [issue #72](https://github.com/IAPro-Community/calango/issues/72) (the administrator-password part; the image and installer parts are already integrated) · nothing here is implemented or approved. Code comes only after the maintainers accept this ADR and after #277, #259 and #261 are merged (they change `deploy/install.sh`, `DEV/DEPLOYMENT.md` and `internal/api/server.go`).

## Context

`DEV/SPECS/modules/pairing-auth.md` says "on the first start of the VPS node, an administrator password is required; no default credential", and `DEV/SECURITY.md` rule 1 says no route is open except `/healthz` and the start of pairing. The spec does not say how the password is created, where it is kept, what it unlocks, or how it is recovered. `DEV/DEPLOYMENT.md` ("Administrator password") records these four questions as open and says the installer does not invent an answer.

What exists today, checked in the code of `develop`:

- **Local token.** One bearer token, kept as the vault item `api-token` (`internal/auth/token.go`, `VaultTokenName`). `calango print-token` prints it (`cmd/calango/main.go`). `POST /v1/auth/rotate-token` replaces it. `PUT`/`DELETE /v1/vault/api-token` are refused as reserved (`internal/api/vault.go`, `reservedVaultName`), and `GET /v1/vault` lists item names.
- **Pairing.** `POST /v1/pairing-codes` (write scope, authenticated) issues an 8-character single-use code valid for 5 minutes. `POST /v1/pair` redeems it without authentication and returns a 256-bit device token. Only SHA-256 digests are stored (`internal/devices/service.go`). `POST /v1/pair` allows 5 attempts per minute per origin, then 429 (`internal/api/devices.go`). The origin is the TCP peer, or the `X-Forwarded-For` client when the peer is in `CALANGO_TRUSTED_PROXIES`. The limiter lives in memory, per origin; there is no global cap.
- **Web client.** The web login exchanges a pairing code for an HttpOnly, SameSite=Strict cookie session (`internal/api/web_sessions.go`): 5 failed logins per minute per origin, session ends after 2 h idle or 12 h total, and it is refused over cleartext outside direct loopback (`webTransportAllowed`). The Web client is on by default only when the daemon listens on loopback; `CALANGO_WEB=1` turns it on elsewhere (`cmd/calango/web.go`).
- **Audit.** `pairing_code.created`, `device.paired` and `device.revoked` are audited (`internal/devices/service.go`).
- **Installer.** `deploy/install.sh` ends by telling the person to run `calango print-token` on the server. No password is asked for or stored. TLS comes from Caddy in the Compose stack (`deploy/Caddyfile`); the node itself does not terminate TLS.

So today, on a VPS, a first device can only be paired by someone who already has a shell on the server (to read the token and create a code). The issue asks for an administrator password. The risk of any password reachable from the Internet is that it becomes the weakest door into a node that runs agents and holds provider keys.

## Options

### A. Password that only issues a pairing code (proposed)

The password never becomes a session or a token. It only unlocks one thing: asking for a single-use pairing code over the network.

- **Create.** On the server, `calango admin-password set` asks twice without echo, never by argument, environment variable or log, minimum 12 characters. The installer offers to run it at the end; with no interactive terminal it only prints the command. The route always exists; until a password exists it refuses every request exactly as it refuses a wrong password. No default password.
- **Store.** Only a salted hash, as a vault item under a reserved name (like `api-token`), so no migration is needed (`DEV/DEPLOYMENT.md` assumed the hash needs one; a reserved vault item avoids that) and the vault master key protects it. Suggested: PBKDF2-HMAC-SHA256, 600,000 iterations, 16-byte random salt, from the Go standard library (`crypto/pbkdf2`, available in Go 1.26), so no new dependency. The reserved name is added to `reservedVaultName`.
- **Use.** A new route `POST /v1/admin/pairing-codes` receives the password and a scope and returns a single-use code valid 5 minutes. The code is then redeemed through the existing `POST /v1/pair` (or web login). The password is never returned, never turned into a token, never stored in a cookie.
- **Protect.** HTTPS only: the same check as web sessions (`webTransportAllowed`), so the direct-loopback cleartext exception is inherited too. It is harmless in practice (loopback is the server itself, and a VPS node behind Caddy does not receive such requests), but the maintainers can drop it for this route. 5 failures per minute per origin plus a global cap on failures, one verification at a time (the hash is deliberately slow), the same answer for a wrong password and for no password set, with the same hashing work done against a fixed dummy hash when none is set, so response time does not reveal it, and an audit event for success and failure that never contains the password.
- **Recover.** Run the same command on the server. No e-mail or reset link. Changing the password does not drop paired devices; those are revoked in the device list.
- **Cost.** One command, one reserved vault item, one route, one limiter, an OpenAPI change with generated SDKs, installer step, docs.

### B. No password: only `print-token` and pairing over SSH

Keep the current model (root shell on the server is the administrator). Add a small `calango pairing-code` command so a person on the server can create a code without calling the API by hand.

- No public route is added, so rule 1 of `DEV/SECURITY.md` stays as is and there is nothing to brute-force.
- Costs: pairing the first device always needs SSH, and the issue's acceptance item "administrative password" changes. This needs the maintainers' agreement because it edits the #72 criterion and the spec rule in `pairing-auth.md`.

### C. Password chosen in the installer

The installer asks for a password (or generates one) and writes it to `.env` or a Compose secret.

- Simple for the first run, but the password sits in a file and often in shell history, process lists or logs; there is no recovery path other than editing the file; a non-interactive install would need a flag or variable carrying a secret.
- Rejected: the installer would handle a long-lived secret that the rest of the product keeps inside the vault.

## Proposed decision

Adopt option A, written down as the answers to the four open questions:

1. **How it is created:** `calango admin-password set` on the server, never over the network, never as an argument. The installer offers it; without a terminal it prints the command. No password means the route refuses every request.
2. **Where it is stored:** a salted PBKDF2 hash in the vault under a reserved item name. No migration.
3. **What it unlocks:** only `POST /v1/admin/pairing-codes`, which issues a single-use 5-minute code. Never a token, never a session, never vault, agents or approvals.
4. **How it is recovered:** the same command on the server. No remote recovery.

Rule 1 of `DEV/SECURITY.md` is already behind the code: it lists only `/healthz` and the start of pairing, but `POST /v1/web/session` (web login) and `DELETE /v1/web/session` (logout) are also public (`internal/api/server.go`). It would change to: no route without authentication, except `/healthz`, the start of pairing, the web login and logout, and the administrator pairing-code route, which answers only over HTTPS and refuses alike when no password is set.

Option B stays on the table as the leaner answer. If the maintainers prefer it, this ADR is replaced by a short one that removes the password from the spec and adds `calango pairing-code`.

## Risks of the public route

| Risk | Answer in this proposal |
|---|---|
| Trial and error | 5 failures per minute per origin, plus a global cap; slow hash; minimum 12 characters; no hint about whether a password is set. |
| Outsider locks the real administrator out | Spending the global cap (or keeping the single verification busy) can make the real administrator's attempts fail for a while. Only this route closes: `calango print-token` and the password command on the server keep working, and paired devices are not affected. |
| Limit that only holds for a moment | The limiter is in memory and per origin. Many origins (a botnet) or a restart reopen the window. The global cap and the slow hash slow this down, but a weak password is still guessable over days. The maintainers should decide whether to add a lockout that survives restarts. |
| Stored hash leaks | The hash lives in the vault, which is sealed by the master key kept outside the data volume. A leaked database alone does not reveal it. A leaked vault key plus database allows offline guessing; hence the slow hash and minimum length. |
| Password changed or lost | Changed by the same command on the server; lost means a person with root on the server sets a new one. Paired devices are not dropped. |
| What a password buys | Whoever has the password can pair a device with full scope, so it is worth as much as the local token. Mitigation to discuss: allow only `approve_only` and `read` through this route (see questions). |
| Audit | Success and failure are audited (origin, scope, result), never the password. The code issue already audits `pairing_code.created`. |
| TLS | The route refuses cleartext, using the same decision as web sessions (direct HTTPS, or a proxy listed in `CALANGO_TRUSTED_PROXIES` that sends `X-Forwarded-Proto: https`). A password typed over plain HTTP is the most likely way to lose it. |

## What stays out

- Any code. This PR adds only this ADR, an index row and a status note in the module spec.
- Accounts, several administrators, e-mail or SMS recovery, password reset links, two-factor login, SSO.
- Turning the password into a session or token, or using it for any route other than the one above.
- Changes to how paired devices, scopes or the local token work.
- Installer, Compose, image and `server.go` changes. They wait for #277, #259 and #261.
- Remote transport and the `addr`/`fp` QR fields (#43/#65).

## Questions for the maintainers

1. Option A (password that only issues a pairing code) or option B (no password, only a `calango pairing-code` command on the server)? B changes the #72 acceptance item.
2. If A: may the password issue a full-access code, or only `approve_only` and `read`?
3. May an install without a terminal (automation) end with no password set, leaving the remote route refusing everything until someone runs the command?
4. Is a lockout that survives restarts wanted, or are the per-origin limit, the global cap and the slow hash enough?

## Consequences

- If accepted, a follow-up change adds `cmd/calango/admin_password.go`, `internal/auth/password.go`, `internal/api/admin_pairing.go`, the reserved name in `internal/api/vault.go`, the route in `internal/api/server.go`, `api/openapi.yaml` with regenerated SDKs, the installer step in `deploy/install.sh`, and updates to `DEV/DEPLOYMENT.md`, `DEV/SECURITY.md` and `DEV/SPECS/modules/pairing-auth.md`.
- Until then nothing changes: administration on the VPS needs root shell access, and `DEV/DEPLOYMENT.md` stays as written.

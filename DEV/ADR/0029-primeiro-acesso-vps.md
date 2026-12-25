# ADR 0029 — First access to the VPS node: a pairing code issued on the server, no administrator password

Status: accepted by the project owner on 2026-12-25 (decision recorded in [PR #311](https://github.com/IAPro-Community/calango/pull/311)) · for [issue #72](https://github.com/IAPro-Community/calango/issues/72) · replaces the password proposed as ADR 0028 in PR #311. Implementation stays subject to CI, independent review and merge into `develop`.

## Context

`DEV/SPECS/modules/pairing-auth.md` asked for an administrator password on the first start of the VPS node without defining it. PR #311 compared a password that issues a code (A), a code issued on the server (B) and a password chosen in the installer (C). The owner's decision is not to invent a flow: use the one that already works in the latest IAPro Nexus release, copying or moving to the SDK what is needed.

Checked in the Nexus source at tag `v1.0.1` (`7e110c6`): Nexus has no administrator password.

- Whoever controls the host issues the first access. `nexus tunnel` prints a one-time invitation on the terminal (`internal/app/tunnel_cmd.go`); the local interface also shows an 8-character code (`docs/architecture/ADR-remote-access-pairing-code.md`). Only the local host session may issue one (`internal/control/web/remote_owner.go`).
- The code is single-use, expires, and carries a role fixed when it is issued (`internal/control/web/auth.go`, `IssueTunnelInvitationWithRole`).
- Ten consecutive wrong codes, from any origin, revoke every pending invitation (`ExchangeAccessCode`, `accessCodeMaxFailures`).

Calango already had the single-use 8-character code, the fixed scope, the expiry and the exchange for a session. It lacked a way to issue the code on the server without building an authenticated request by hand, and the global limit: the existing one is per origin, so guesses spread over many addresses were not bounded.

The IAPro-SDK version in `go.mod` has no access-code component (its `remoteconnect` package deals with signed device identities and grants), so there is nothing to consume from it.

## Decision

1. The VPS node has no administrator password. Control of the server is the administration, as in Nexus.
2. `calango pairing-code --scope full|approve_only|read`, run on the server, asks the running daemon for a code over loopback. The scope has no default, so full access is always explicit. Only the code goes to stdout. No route is added.
3. `core.PairingMaxFailures` (10) consecutive wrong codes, from any origin, revoke every pending code, with the audit event `pairing_code.revoked`. The revocation and its audit event are one transaction; while it is owed and not stored, no code is issued or redeemed. A right code restarts the count; malformed codes do not count, because they cannot match. It covers `POST /v1/pair` and the Web login, which share `devices.Service.Pair`.
4. Recovery is issuing another code on the server.
5. The rule is rewritten over Calango's pairing service; no Nexus file is copied. Moving it to the SDK is worth it once a second product consumes it from there.

## Differences from Nexus, kept on purpose

- The code lasts 5 minutes instead of 15, and only its digest is stored.
- The count restarts after the revocation, so one stray wrong code does not kill the next code issued.
- There is no tunnel or link with the secret: the node already sits behind TLS (Caddy) or a private network.

## Consequences

- The acceptance item "administrative password" of #72 becomes "first access by a code issued on the server".
- The other acceptance items of #72 (clean install on a reference server, authorized image publication) and #45 are not affected and stay open.
- The installer shows the command only when the image declares it (`LABEL calango.pairing-code=1`), because it also installs older images.
- Pairing the first device needs a shell on the server. Later devices can be paired from any client with `full` scope, as before.
- An outsider can waste **every** pending code by sending ten wrong ones, not just one. Active devices and their tokens stay valid; the person issues new codes on the server. The per-origin limit still applies.
- The count lives in memory, is not durable and restarts with the daemon. Pending codes last at most 5 minutes, and an outsider cannot restart the daemon.

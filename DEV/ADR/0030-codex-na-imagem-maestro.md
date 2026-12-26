# ADR 0030 — Codex CLI inside the `maestro` node image

Status: accepted by the project owner on 2026-12-26 · for [#72](https://github.com/IAPro-Community/calango/issues/72) and [#188](https://github.com/IAPro-Community/calango/issues/188) · builds on ADR 0013 (CLI as a provider), ADR 0018 (approvals for writes) and ADR 0021 (execution boundary). Publishing the image stays a separate decision.

## Context

#188 requires an external action with approval on the VPS node. Only CLI accounts receive Calango's tools: `internal/anthropic` ignores `Request.Tools`. No node image had a CLI, so an agent on a VPS could not ask for an approval at all.

## Options

- **A. Ship the Codex CLI in the `maestro` image.** Reuses the harness, gateway and approvals that exist. The image grows.
- **B. Run tools in the Anthropic API account.** No CLI, but it needs a tool loop, its accounting and its recovery written from scratch.
- **C. Install the CLI at run time.** Small image, but the node would run code that no release pinned or tested.

## Decision

1. Option A. `deploy/codex/package-lock.json` pins the version (0.180.0) and the SHA-512 for each platform; `npm ci --ignore-scripts` installs it. An upgrade is a pull request and must pass `deploy/test/codex-node-e2e.sh`.
2. The core still has no vendor dependency: the daemon does not link or require Codex, the `minimal` image does not carry it, and other providers keep working.
3. The image has no account. Whoever controls the server signs in with `deploy/prepare-agent.sh --provider codex`: by the browser (`--device-auth`) or by API key through standard input (`--key-stdin`).
4. The account may not be labelled `default`: that login lives in the container's home and is lost when the container is recreated. The script uses `vps`, stored in `/data/accounts/codex/<label>`.

## What a real Codex does inside the node

Checked with the real CLI, under the restrictions of the installer's Compose file, against a local fake of the OpenAI API:

- External writes wait for the approval; approving runs them once; denying has no effect.
- **Native commands do not run.** Docker's default profile refuses the namespace that Codex's sandbox needs, and Codex reports a failure instead of running without it. On a node, an agent acts only through the connectors it was granted. The test fails if this ever changes.

## Consequences

- The image grows from about 248 MB to 684 MB unpacked (amd64).
- **The Codex login is a file (`auth.json`, mode 0600) in the data volume, outside the vault.** The data backup therefore contains it. The guides and the scripts say so.
- The node's user can read the vault key and the database, as before. What keeps an agent away from them is that native commands do not run. **Do not enable user namespaces, add capabilities or relax seccomp for this container**: `workspace-write` limits writes, not reads.
- Codex is Apache-2.0; its `LICENSE` and `NOTICE` go to `/usr/share/licenses/codex/`. The npm package also carries third-party binaries (among them bubblewrap and ripgrep) without their license texts. **This must be reviewed (#42) before the image is published.**
- Not checked: a real OpenAI account, a real VPS, and cost against the provider's dashboard.

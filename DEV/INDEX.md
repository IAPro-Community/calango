# Documentation index — Calango

## Entrega e design

- [Contrato obrigatório de Design System](../design.md)
- [Matriz Figma, implementação e regressão visual](DESIGN_TRACEABILITY.md)
- [Piloto Web: transporte, segurança e validação](WEB_PILOTO.md)
- [Guia do piloto Web: participantes e equipe](GUIA_PILOTO_WEB.md)
- [Missão Linux conjunta: plano operacional](overnight/GOAL.md)
- [Inventário vivo e classificação do candidato Linux](overnight/STATUS.md)
- [Resultado técnico Linux, artefatos e roteiro de homologação](overnight/RESULTADO.md)
- [Promoção e elegibilidade de encerramento de issues/PRs](overnight/MERGE_E_ENCERRAMENTOS.md)
- [Plano overnight do MVP com três subagentes](OVERNIGHT_MVP.md)
- [Sprint de convergência até 02/12/2026](SPRINT_2026-12-02.md)
- [Ownership e integração da execução overnight](OVERNIGHT_OWNERSHIP.md)
- [Relatório final da execução overnight do MVP](OVERNIGHT_REPORT.md)

- [Ondas de entrega e sprints](ONDAS_DE_ENTREGA.md)
- [Styleguide e catálogo executável](STYLEGUIDE.md)
- [Aceite de custos e auditoria](COST_AUDIT_ACCEPTANCE.md)
- [Replicar o fluxo em outro projeto](REPLICAR_FLUXO.md)
- [Como publicar uma release](RELEASE.md)

## Planejamento e histórico

| File | Purpose |
|---|---|
| [HANDOFF.md](HANDOFF.md) | registro histórico, não fila operacional |
| [CONTEXT.md](CONTEXT.md) | current project state |
| [SPECS/ACTIVE.md](SPECS/ACTIVE.md) | registro histórico; contrato de trabalho na issue |
| [SPECS/ROADMAP.md](SPECS/ROADMAP.md) | phases and numbered tasks |
| [TODO_V1.md](TODO_V1.md) | snapshot histórico; backlog operacional no GitHub |
| [../CONTRIBUTING.md](../CONTRIBUTING.md) | how to contribute (public) |
| [../LICENSE](../LICENSE), [../COMMERCIAL.md](../COMMERCIAL.md), [../CLA.md](../CLA.md), [../TRADEMARKS.md](../TRADEMARKS.md) | license, commercial license, contributor agreement and trademarks |
| [../docs/guia/README.md](../docs/guia/README.md) | guia de uso em pt-BR: primeiros passos, pareamento, VPS, Maestro e privacidade |
| [WORKLOG.md](WORKLOG.md) | short history of what was done |
| [VERIFY.md](VERIFY.md) | what was verified |

## Product

| File | Purpose |
|---|---|
| [PLANO.md](PLANO.md) | full overview: vision, modules, roadmap |
| [COMPETITIVE_LANDSCAPE.md](COMPETITIVE_LANDSCAPE.md) | competitors, current sources and implications for V1 |
| [ORQUESTRADOR_MAESTRO.md](ORQUESTRADOR_MAESTRO.md) | embedded Orquestrador Maestro, updated through npm |
| [PRODUCT_HYBRID.md](PRODUCT_HYBRID.md) | PC + VPS + phone model, connections |
| [MONETIZATION.md](MONETIZATION.md) | plans, add-ons, billing |
| [BRAND/BRAND.md](BRAND/BRAND.md) | logo, palette, typography, motion |
| [DESIGN_SYSTEM_V1.md](DESIGN_SYSTEM_V1.md) | Figma V1 Design System, 21 screens and FigJam architecture/flows |

## Engineering

| File | Purpose |
|---|---|
| [ARCHITECTURE.md](ARCHITECTURE.md) | layers and packages |
| [DATA_MODEL.md](DATA_MODEL.md) | SQLite tables and events |
| [SECURITY.md](SECURITY.md) | threat model and defenses |
| [CONVENTIONS.md](CONVENTIONS.md) | code standards for Go, TS, Dart, tests |
| [DEPLOYMENT.md](DEPLOYMENT.md) | Docker, VPS, TLS, Tailscale |
| [TECHNICAL_DELIVERY.md](TECHNICAL_DELIVERY.md) | technical flow, CI, release, migrations and rollback |
| [CI_NATIVA.md](CI_NATIVA.md) | CI nativa Linux/Windows/macOS: matriz, smoke do daemon, skips e gates de homologação |
| [BACKUP_RESTORE.md](BACKUP_RESTORE.md) | offline local data backup, vault-key requirements and restore-before-rollback procedure |
| [INSTALADOR_WINDOWS_INTERNO.md](INSTALADOR_WINDOWS_INTERNO.md) | instalador Windows interno não assinado: como gerar, testar em VM e limitações (#116) |
| [REVISAO_LICENCAS.md](REVISAO_LICENCAS.md) | revisão de originalidade e licenças, textos em third_party e check automático |
| [E2E_DESKTOP.md](E2E_DESKTOP.md) | E2E do desktop com Playwright Electron, daemon real e provider fake |
| [../api/openapi.yaml](../api/openapi.yaml) | API contract (source of the TS and Dart SDKs) |
| [../packages/tokens/tokens.json](../packages/tokens/tokens.json) | design tokens (source of CSS and ThemeData) |
| [../packages/tokens/figma-manifest.json](../packages/tokens/figma-manifest.json) | Figma V1 collection, component and screen node IDs |
| [../packages/i18n/messages.json](../packages/i18n/messages.json) | interface catalog in en/pt-BR/es, source of the TypeScript and ARB files |
| [PACOTE_DESKTOP_LINUX_MACOS.md](PACOTE_DESKTOP_LINUX_MACOS.md) | pacotes do desktop: .deb/AppImage validados em contêiner, gate de LICENSE/NOTICE/third_party e DMG pendente de credenciais (#40) |

## Decisions (ADR)

| ADR | Decision |
|---|---|
| [0001](ADR/0001-nucleo-em-go.md) | Core in Go, single `calango` binary |
| [0002](ADR/0002-sqlite-por-no.md) | SQLite per node, no cgo |
| [0003](ADR/0003-desktop-electron.md) | Desktop in Electron with `calango` as a child process |
| [0004](ADR/0004-mobile-flutter.md) | Mobile in Flutter; sharing through the contract |
| [0005](ADR/0005-transporte-tailscale.md) | Tailscale as the initial transport |
| [0006](ADR/0006-codigo-original.md) | Original code; references for reading only |
| [0007](ADR/0007-gateway-de-modelo.md) | Single model gateway with budget |
| [0008](ADR/0008-replicacao-por-eventos.md) | Node-to-node replication by events; code through git |
| [0009](ADR/0009-orquestrador-maestro.md) | Orquestrador Maestro embedded, updated through the official npm channel |
| [0010](ADR/0010-licenca-agpl-dupla.md) | Open source under AGPL-3.0, with commercial license, CLA and trademark policy |
| [0011](ADR/0011-reuso-agenticos.md) | Port Apache-2.0 code from AgenticOS into Go, TypeScript and Dart; amends ADR 0006 for that source |
| [0012](ADR/0012-vault-envelope.md) | Vault stores envelope-encrypted values in SQLite; master key from the OS keyring or a deployment secret |
| [0013](ADR/0013-harness-cli-como-provedor.md) | Agent CLI harnesses run as gateway providers (Codex first); refines the harness spec's interface for V1 |
| [0014](ADR/0014-maestro-isolamento.md) | Maestro installs into `<calango-home>/maestro/` with telemetry off; its Codex target uses its own `CODEX_HOME` (owner choice) |
| [0015](ADR/0015-websocket-gorilla.md) | WebSocket `/v1/events` uses `github.com/gorilla/websocket` v1.5.3 (BSD-2-Clause); header auth only; in-memory fan-out with no replay |
| [0016](ADR/0016-cadeia-de-provedores.md) | Agent has an ordered provider chain with fallback before first output; provider accounts are named rows, secrets stay in the vault or isolated CLI homes |
| [0017](ADR/0017-rotina-dispara-execucao.md) | A routine fires one agent run per attempt in one DM per routine; the agent's reply ends with a `ROUTINE:` control line for news and finish |
| [0025](ADR/0025-ui-kit-desktop.md) | Desktop UI kit in `apps/desktop/src/lib` (shadcn + Tailwind 4, `@` alias), semantic dark/light theme over the tokens, legacy styles in a lower cascade layer |
| [0026](ADR/0026-go-minimo-1-25.md) | Go minimum 1.25 so the MCP go-sdk can move to v1.4.1 (security alerts); CI, build image and guides on 1.25 — superseded by 0027 |
| [0027](ADR/0027-go-minimo-1-26.md) | Go minimum 1.26 so `golang.org/x/net` can move to v0.62.0 (9 advisories); build image and guides on 1.26 |
| [0029](ADR/0029-primeiro-acesso-vps.md) | First access to the VPS node: pairing code issued on the server, no administrator password; ten consecutive wrong codes revoke the pending ones (model from IAPro Nexus v1.0.1) |
| [0030](ADR/0030-codex-na-imagem-maestro.md) | Codex CLI pinned in the `maestro` node image, without an account; writes wait for Calango's approval and native commands do not run on the node |
| [0024](ADR/0024-sdk-dart-e-tema-flutter.md) | Dart SDK and Flutter theme generated by repository Node scripts (no Java, no build_runner); drift checked without Dart, Flutter 3.47.9 gates in CI |
| [0022](ADR/0022-importacao-de-skills.md) | Skill import reads only authorized roots, copies versions by hash into the data directory and keeps the index in a JSON file; `/v1/skill-imports` |

## Module specs (`SPECS/modules/`)

| Module | Phase |
|---|---|
| [agents](SPECS/modules/agents.md) | 1 |
| [conversations](SPECS/modules/conversations.md) | 1 |
| [config](SPECS/modules/config.md) | 0 |
| [harness](SPECS/modules/harness.md) | 1 |
| [gateway](SPECS/modules/gateway.md) | 1 |
| [maestro](SPECS/modules/maestro.md) | 1 (install), 3 (update) |
| [routines](SPECS/modules/routines.md) | 1 |
| [approvals](SPECS/modules/approvals.md) | 1 |
| [memory](SPECS/modules/memory.md) | 1 |
| [tools-mcp](SPECS/modules/tools-mcp.md) | 1 |
| [vault](SPECS/modules/vault.md) | 1 |
| [desktop-electron](SPECS/modules/desktop-electron.md) | 1 |
| [pairing-auth](SPECS/modules/pairing-auth.md) | 2 |
| [mobile-flutter](SPECS/modules/mobile-flutter.md) | 2 |
| [push](SPECS/modules/push.md) | 2 |
| [nodes-sync](SPECS/modules/nodes-sync.md) | 3 |
| [licensing-billing](SPECS/modules/licensing-billing.md) | 3 |
| [cloud](SPECS/modules/cloud.md) | 2–3 |
| [ade](SPECS/modules/ade.md) | 4 |
| [skills](SPECS/modules/skills.md) | 4 (F4-T07 foundation delivered early) |
| [browser](SPECS/modules/browser.md) | 5 |
| [computer-use](SPECS/modules/computer-use.md) | 5 |
| [channels-teams](SPECS/modules/channels-teams.md) | 6 |

## Site

`site/index.html`: static product presentation page. Interface in English (default), Brazilian Portuguese and Spanish.

## Governança e qualidade

- [GOVERNANCE](../GOVERNANCE.md)
- [Regras de responsabilidade: Calango × IAPro-SDK × Nexus](REGRAS_SDK_NEXUS.md) — nunca replicar no host lógica do SDK ou do Nexus; consumir, não duplicar.
- [Implantação da governança](GOVERNANCE_BOOTSTRAP.md)
- [Auditoria retroativa](AUDITORIA_RETROATIVA.md)
- [Auditoria de acessibilidade](AUDITORIA_ACESSIBILIDADE.md) — desktop e site: teclado, árvore de acessibilidade e contraste (issue #48)
- [Planejamento de produto](PLANEJAMENTO_PRODUTO.md)
- [GitHub Issues](https://github.com/IAPro-Community/calango/issues) — fonte operacional.
- Qualidade e revisão técnica: PR #114 / issue #51.

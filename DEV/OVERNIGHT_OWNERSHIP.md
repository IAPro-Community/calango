# Ownership e integração — execução overnight do MVP (v0.2.0)

Base comum dos três recortes: `3a681a3` (branch de integração `integration/overnight-mvp`, que contém `origin/develop` em `2557e23` + documentos do plano). PR consolidado: #214.

## Repartição por caminho

| Caminho / artefato | Dono | Observações |
|---|---|---|
| `internal/approvals`, `internal/mcpgw`, `internal/vault`, `internal/store/**` e migrações | A (Core/MCP) | Alterações de schema só pela A, com migração imutável |
| `internal/api/approvals.go` e rotas MCP | A | Convenção com C antes de mudar contrato |
| `internal/harness`, `internal/gateway`, `internal/providers`, `internal/anthropic` | C (SDK/qualidade) | C não altera regras de aprovação do A |
| `go.mod`, `go.sum`, `.github/workflows/**`, `scripts/**`, `third_party/**`, `NOTICE` | C | Único escritor de dependências |
| `apps/web/**`, `packages/ui/**`, `apps/desktop/src/renderer/**` | B (Produto Web) | Reuso obrigatório do Design System (design.md) |
| `packages/i18n/messages.json`, `package.json`, `package-lock.json` da raiz | B | C e A não editam; gerados por scripts da base |
| `internal/api/web_sessions.go` (novo), `internal/webui/**` (novo) | B | Endpoints de sessão do Web |
| `internal/store/**`, `internal/mcpgw/**`, `internal/approvals/**`, `internal/vault/**` | não editar por B/C | Mudança lewat do coordenador ou do dono |
| `DEV/**` (documentação operacional) | Coordenador | Registro de evidências e worklog |

## Lock lógico por artefato compartilhado

| Artefato | Lock | Regra |
|---|---|---|
| `go.mod` / `go.sum` | C | A e B não alteram; se precisarem, enviam requisito ao coordenador |
| `package.json` / `package-lock.json` | B | C não adiciona dependências npm |
| `packages/i18n/messages.json` | B | Texto de UI apenas pelo catálogo |
| `packages/tokens/**` (saída gerada) | ninguém edita à mão | `node scripts/generate-tokens.mjs` |
| `internal/store/migrations/**` | A | Numeração imutável, sem reescrever migração existente |
| `api/openapi.yaml` | Coordenador | B/C/A registram requisito; alteração isolada |

## Dependências e ordem de integração

1. Contrato de segurança/persistência de aprovação e contrato de providers (A e C) — fixam o formato do resultado persistido e o fallback pré-saída.
2. Serviços do core e testes correspondentes (A).
3. Shell e Design System do Web (B), consumindo a API existente.
4. Conversa, rotina diária e aprovação no Web (B), com idempotência alinhada ao core (A).
5. E2E integrado, regressões, CI e quality gate (C + coordenador).

Conflitos são resolvidos pelo coordenador no branch único `integration/overnight-mvp`, sem publicar branches concorrentes e sem rebase forçado.

## Worktrees locais

| Recorte | Worktree | Branch local |
|---|---|---|
| A — Core/MCP | `/projetos/kiver/worktrees/wt-a` | `overnight/a-core` |
| B — Produto Web | `/projetos/kiver/worktrees/wt-b` | `overnight/b-web` |
| C — SDK/qualidade | `/projetos/kiver/worktrees/wt-c` | `overnight/c-sdk` |
| Coordenador | `/projetos/kiver/worktrees/coord` | `integration/overnight-mvp` |

Somente o coordenador integra na branch remota consolidada (PR #214).

## Ambiente de verificação

- Go: usar `GOCACHE=/tmp/opencode/gocache` (o cache padrão do usuário pertence ao root e falha com "permission denied"); usar `GOFLAGS=-buildvcs=false` se houver erro de VCS stamping.
- Baseline da base `3a681a3`: `go test ./... -count=1` verde em todos os pacotes, exceto `internal/pty` (`TestSessionEnvironmentHasNoSecrets`), que exige `TERM` no ambiente — falha de ambiente pré-existente, não de código.
- Causa real da falha de `internal/pty` neste host: `~/.local/bin/env` é um wrapper em shell (ajusta `PATH` e sai com 0) e precede `/usr/bin/env` no `PATH`, então o comando `env` do teste não imprime o ambiente do terminal. Não é defeito do repositório e não exige alteração de código; o CI nativo do PR #214 executa esse job com `TERM` e ambiente próprios, passando.

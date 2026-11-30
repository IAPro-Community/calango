# Relatório final — execução overnight do Calango v0.2.0

Candidato: branch única `integration/overnight-mvp` (PR #214). Base: `origin/develop` @ `2557e23`.
Plano de execução: `DEV/OVERNIGHT_MVP.md`. Contrato de UI: `design.md`. Ownership e locks: `DEV/OVERNIGHT_OWNERSHIP.md`.

## 1. Resumo executivo

A execução integrou na branch única o máximo verificável do MVP v0.2.0 sem sacrificar proteção, teste ou revisão: o núcleo de aprovação/MCP ganhou **durabilidade criptografada do resultado**, **efeito único por intenção** e **prova de integração pela API**; o **MVP Web** passou a existir com o Design System oficial extraído para fonte única e sessão de navegador revogável; o **SDK/dependências** subiu o MCP go-sdk, corrigiu um advisory alcançável e fixou um contrato de conformidade de adaptadores.

**Veredito:** `GO_TÉCNICO` do **núcleo** (com pendências de homologação humana e de provider real); **NO-GO para o piloto Web** até E2E com navegador real, isolamento demonstrado entre duas pessoas, terminação TLS do nó de referência e aceite humano do gate #188.

## 2. Issues — estado real por critério

| Issue | Estado | Evidência | O que falta |
|---|---|---|---|
| #31 (núcleo assist local) | IMPLEMENTADO_LOCAL | `internal/api/nucleus_proof_test.go`: `TestNucleusProofConversationStreamsAndRecordsUsage`, `TestNucleusProofRoutineRunsOnce`, `TestNucleusProofApprovalDurabilityAndDenial`; `go test ./...` verde | provider real autorizado e aceite humano |
| #54 (MCP efeito único) | IMPLEMENTADO_LOCAL | dedupe por `(run_id, action_digest, target)` com índice `0018`, teste de 8 concorrência, recibo durável | — |
| #57 (MCP consulta de recibo) | IMPLEMENTADO_LOCAL | `internal/mcpgw/results.go` + `internal/store/approval_results.go`, TTL 1 h, purga, rotação tolerante, negação cross-run | — |
| #213 (PR absorvido) | ABSORVIDO no #214 | 4 commits cherry-picked com autoria preservada | merge do #214 fecha o #213 |
| #53 (providers reais) | PARCIAL | conformidade Codex/Anthropic com fixtures sanitizadas | execução contra provider real (credencial + orçamento) |
| #113 (fronteira de execução) | PARCIAL | fail-closed sem capacidade comprovada, fallback só antes da saída, cancelamento com encerramento de descendentes (setpgid + job object no Windows) | matriz de capacidades com provider real |
| #117 (conformidade) | IMPLEMENTADO_LOCAL | `internal/conformance` delegando a `routing.CanAdvanceChain` do IAPro-SDK | homologação real |
| #120 (CI nativa) | PARCIAL | matriz conferida e jobs nativos no CI | execução dos runners após as correções de Windows |
| #126 (performance) | PARCIAL | `scripts/performance-baseline.mjs` + `DEV/PERFORMANCE_BASELINE.md` (cold start, latência p50/p95, RSS, tamanho, SHA-256) | limiares de regressão e cenários longos |
| #175 (Design System) | PARCIAL | kit único em `packages/ui`, contraste WCAG nos dois temas, `apps/web/src/design.test.ts` | **screenshot real** (gate visual não aceito) |
| #187 (épico Web) | PARCIAL | shell, conversa, rotina, aprovações, estados | E2E com navegador real |
| #188 (gate do piloto) | **BLOQUEADO** | — | aceite humano, piloto de 7 dias, E2E real |
| #193 (deps/CVEs) | IMPLEMENTADO_LOCAL | Go 1.25.0, `go-sdk` MCP v1.8.0, **GO-2026-6278** corrigido (verificado por `govulncheck` antes/depois) | 9 advisories de `x/net` não alcançáveis, corrigidos em x/net ≥ v0.57 (exige Go 1.26 — decisão do dono) |
| #204 (acesso Web) | IMPLEMENTADO_LOCAL | evidência runtime real (sessão 201, cookie `HttpOnly`/`SameSite=Strict`, rota privilegiada 403, CSRF 403, `Origin` externo 403, CSP, 0 segredo em log, sessão em memória) | isolamento demonstrado entre duas pessoas; TLS no nó |
| #205 (conversa Web) | PARCIAL | streaming, histórico, cancelamento, retry, reconexão sem duplicar, custo conhecido/estimado/desconhecido | criação de agente no Web (rota de privilégio); provider real |
| #206 (rotina Web) | IMPLEMENTADO_LOCAL | rotina diária com fuso explícito, pausar/retomar, execução agora, histórico, último plano após reconexão, aprovação/negação com recibo | idempotência do disparo manual coordenada com o núcleo |

## 3. Commits e PRs

- Branch de integração: `integration/overnight-mvp` — 37+ commits sobre `develop`, reconciliação sem divergência (`merge-base = 2557e23`).
- PR consolidado: **#214** (título e corpo atualizados com escopo, verificações, limitações e pendências).
- PR #213: commits absorvidos por cherry-pick, sem duplicar código já integrado.
- PR do IAPro-SDK: ver seção 6.
- Nenhum commit em `main`/`develop`, nenhum release, nenhuma alteração de ruleset, nenhuma branch remota nova além da de integração já existente.

## 4. Verificação executada (resultados reais)

```
go build ./...                                  OK
go vet ./...                                    OK
gofmt -l cmd internal                           (vazio)
go test ./... -count=1                          todos os pacotes ok
go test -race (approvals, mcpgw, store, api, cmd) ok
govulncheck ./...                               0 vulnerabilidades alcançáveis
npm run contracts:check                         8/8 + SDK TS e Dart sem drift
npm run licenses:check                          third-party licenses ok
npm run test -w apps/web                        35 testes
npm run test -w packages/ui                     39 testes
npm run test:renderer -w apps/desktop           70 testes
npm run quality                                 format, lint, contracts, licenses, typecheck, testes e build
```

Evidência runtime independente (binário real, data dir e vault descartáveis): `/healthz` 200; sem token 401; com token 200; `POST /v1/web/session` 201 com cookie `HttpOnly; SameSite=Strict`; rota privilegiada por cookie 403; escrita sem CSRF 403; `Origin` externo 403; `/web/` 200 com CSP `default-src 'self'; frame-ancestors 'none'`, `nosniff` e `X-Frame-Options: DENY`; token ausente do log do daemon; após restart, cookie invalidado (401) e token local preservado (200).

## 5. Aderência ao Design System

- Kit **fonte única** extraído para `packages/ui` (`Button`, `Badge`, `Card`, `Field/Input/Select/Textarea`, `NavItem`, `NodePill`, `ApprovalCard`, `StatCard`, `PageHeader`, `BrandMark`, `cn`) com o alias do desktop apontando para ele — sem kit duplicado.
- Web e desktop consomem os **mesmos tokens** (`--cl-*`/`--calango-*`), os **mesmos componentes** e o **mesmo catálogo i18n** (pt-BR/en/es).
- `grep` de cor hardcoded em `apps/web/src`: **0** ocorrências de hex e **0** de `rgb()/hsl()` (também travado por `apps/web/src/design.test.ts`).
- Contraste WCAG verificado nos dois temas (`packages/ui/src/styles/contrast.test.ts`); temas dark/solar/system com `data-theme` e script de boot sem flash.
- Desvio do contrato `design.md` registrado: o texto cita `apps/desktop/src/lib` e `theme.css`, que na base real eram `src/renderer/theme.ts` e `src/renderer/styles.css` — o kit foi extraído para `packages/ui` mantendo a compatibilidade do alias, sem criar uma terceira versão.

## 6. SDK (IAPro-SDK)

Pin consumido pelo Calango: `github.com/IAPro-Community/IAPro-SDK v0.0.0-20261127235909-94e05c07c1e8` (inalterado nesta execução). A lógica genérica proposta (grupo de processos/limpeza de descendentes, vocabulário de conformidade, contagem de uso monotônica) foi implementada no SDK em PR próprio; o pin do Calango **não** foi alterado: a atualização depende da integração do PR do SDK e da autorização do mantenedor.

## 7. Gates

- **G0 (#31 + #175)**: núcleo comprovado por testes de integração pela API real; #175 **parcial** — falta evidência visual (screenshot), portanto o gate de styleguide **não** está satisfeito.
- **G1 (#204 → #205 → #206, #188)**: #204/#205/#206 com código e evidência local; **#188 não satisfeito** — sem E2E com navegador real e sem aceite humano.
- **G2 (Windows/mobile)**: não avançada — depende do gate G1.

## 8. Pendências de homologação humana

1. Revisão humana do diff e do PR #214 (nenhum merge foi feito por agente).
2. Captura de screenshot real do catálogo e das telas Web (dark e solar, 390/768/1440, teclado) para fechar o gate de #175.
3. E2E com navegador real (login, revogação, reconexão, streaming, aprovação) — #187/#188.
4. Teste de isolamento entre duas pessoas/instâncias (#204).
5. Terminação TLS do nó de referência para emitir o cookie com `Secure`.
6. Execução com provider real autorizado (Codex/Anthropic), com orçamento e perfil dedicados.
7. Execução dos runners nativos e do smoke de assinatura fora deste ambiente (#120).
8. Piloto de 7 dias com 5 pessoas — **não** simulado nesta execução.

## 9. Próximas atividades estritamente necessárias para o piloto

1. Mergear o PR #214 em `develop` (autorização do mantenedor) e fechar o #213 absorvido.
2. Rodar o E2E Web com navegador real e anexar as evidências de #188.
3. Capturar os screenshots de #175 e obter o aceite de styleguide.
4. Provisionar o nó de referência com TLS e validar o cookie `Secure` + CSP com domínio fixo.
5. Fechar o isolamento por participante com duas instâncias e teste negativo.
6. Integrar o PR do IAPro-SDK e atualizar o pin do Calango após o merge do SDK.
7. Executar uma sessão autorizada com provider real e registrar custo/consumo sanitizado.

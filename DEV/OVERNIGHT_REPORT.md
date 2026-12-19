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

- Branch de integração: `integration/overnight-mvp` — 89 commits sobre `develop`, reconciliação sem divergência (`merge-base = 2557e23`); **merge por squash em `2303e5d`**.
- PR consolidado: **#214**, mergeado na `develop` em 2026-11-30 (`2303e5d`).
- PR #213: superseded pelo #214 (contrato corrigido para consumo único) e **fechado** com o registro do que entrou e do que foi superado.
- PR do IAPro-SDK: ver seção 6.
- Rodada de revisão humana sobre o PR: `CHANGES_REQUESTED` com quatro bloqueios (máscara de argumentos em listas, contrato de `failNext`, contrato de leitura repetível contra a política da #57, corrida na vaga de sessão Web). Os quatro foram corrigidos, as threads foram respondidas e fechadas, e o PR saiu de draft com **34/34 checks verdes**.
- PRs que entraram na `develop` depois do candidato: **#221** (resgate do estado solto: código de erro `model_not_supported`, tolerância a aviso do npm e asserções de conta), **#223** (revogação do dispositivo `web` quando a sessão termina, poda das origens do limitador de login e limite de 256 KiB medido no payload serializado), **#222** (fake do Codex em Go, com o harness rodando também no Windows) e **#225** (achados de acessibilidade D13, D15, S3 e S4).
- Nenhum commit em `main`, nenhum release, nenhuma alteração de ruleset. As branches remotas já mergeadas ou superadas foram removidas depois do merge (ver seção 10).

## 4. Verificação executada (resultados reais)

```
go build ./...                                  OK
go vet ./...                                    OK
gofmt -l cmd internal                           (vazio)
go test ./... -count=1                          29 pacotes ok
go test -race (approvals, mcpgw, store, api, webui, cmd) ok
govulncheck ./...                               0 vulnerabilidades alcançáveis
npm run contracts:check                         8/8 + SDK TS e Dart sem drift
npm run licenses:check                          third-party licenses ok
npm run test -w apps/web                        42 testes
npm run test -w packages/ui                     39 testes
npm run test:main -w apps/desktop               42 testes
npm run test:renderer -w apps/desktop           70 testes
npm run quality                                 exit 0 (format, lint, contracts, licenses, typecheck, web:build, go, desktop, web e ui)
```

CI do PR #214 no candidato com as correções de Windows: **34 checks verdes, 0 falhas** (inclui `Nativo windows-latest`, `Nativo ubuntu-latest`, `Nativo macos-latest`, `web`, `quality-gate`, `desktop`, `desktop-e2e` e `baseline de performance` nos três SOs).

### Rodada de revisão humana (pós-congelamento)

Os quatro bloqueios da revisão foram corrigidos e verificados localmente antes do merge:

| Bloqueio | Correção | Evidência |
|---|---|---|
| Segredo em lista de argumentos não mascarado | `maskArgs` passa a percorrer `[]any` além de mapas | `TestSanitizeArgsMasksSecrets` com lista de objetos |
| `failNext` não era falha única | estado limpo no match; `failRoutes` novo para falha persistente | `apps/web` 42 testes verdes |
| Leitura repetível contra a política da #57 | entrega única com remoção condicional pelo mesmo ciphertext e `key_version`; `Results.Read` deixou de ser exportada | `TestConcurrentConsumeDeliversOnce`, `TestResultSurvivesRestartWithoutRepeatingWrite`, `TestCorruptStoredResultIsUnavailableWithoutRepeatingWrite` |
| Corrida na última vaga de sessão Web | reserva antes do pareamento, devolução em falha e revogação do dispositivo órfão | `TestWebSessionReservationIsRaceFree` |

Também foi corrigida a preparação do job `desktop-linux-package`, que falhava por rede do runner: o `apt-get update` do contêiner saía com código 0 mesmo sem índice baixado, e a imagem base não traz o pacote de certificados. A preparação passa a conferir o candidato de `curl`, a copiar o conjunto de CA do runner para o lugar canônico e a tentar as fontes em HTTPS e no espelho alternativo. As duas imagens continuam instalando, atualizando, subindo o daemon, conferindo licenças e removendo o pacote.

Evidência runtime independente (binário real, data dir e vault descartáveis): `/healthz` 200; sem token 401; com token 200; `POST /v1/web/session` 201 com cookie `HttpOnly; SameSite=Strict`; rota privilegiada por cookie 403; escrita sem CSRF 403; `Origin` externo 403; `/web/` 200 com CSP `default-src 'self'; frame-ancestors 'none'`, `nosniff` e `X-Frame-Options: DENY`; token ausente do log do daemon; após restart, cookie invalidado (401) e token local preservado (200).

## 4b. Revisões cruzadas entre os recortes

Foram feitas três revisões cruzadas, todas com achados reais e correções aplicadas antes do congelamento:

| Revisão | Revisor → alvo | Veredito | Achados corrigidos |
|---|---|---|---|
| Persistência, atomicidade, efeito único | C → núcleo do A | APROVADO COM RESSALVAS | dedupe de intenção por `(run, digest, target)` (ALTA), `Sweep` de pendências no boot/ticker, rotação tolerante a envelope ilegível, limite de resultado antes de serializar, CAS por `key_version`, `recover` no dispatch |
| Autorização do Web (#204) | A → Web do B | APROVADO COM RESSALVAS | `POST /v1/agents` removido da allowlist (criava agente `trusted` sem gate), `POST /v1/routines` incluído (a tela usava a rota e recebia 403), `theme-boot.js` servido como JS, CSRF no logout, limitador de login separado, CSP e `Secure` endurecidos |
| Estados de aprovação e UX | B → núcleo do A | APROVADO COM RESSALVAS | `args` mascarados na resposta (segredo em argumento não chega à tela), `seq`/`digest`/`decided_at`/`expires_at` no contrato e no OpenAPI, `outcome_reason` sanitizado e limitado |

As sondagens foram executadas em binário real com data dir/vault descartáveis (63 requisições no Web, incluindo traversal, CSRF, `Origin`, WebSocket, revogação e rate limit), não apenas por leitura de código.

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

1. Revisão humana do diff e do PR #214 — **concluída**: a revisão bloqueante foi respondida commit a commit, as quatro threads foram fechadas e o CI do HEAD final ficou com 34/34 checks verdes. A aprovação humana cobre a sessão Web e a persistência cifrada dos resultados; ela não cobre os aceites de #175/#188, TLS no nó, isolamento entre participantes nem provider real.
2. Captura de screenshot real do catálogo e das telas Web (dark e solar, 390/768/1440, teclado) para fechar o gate de #175.
3. E2E com navegador real (login, revogação, reconexão, streaming, aprovação) — #187/#188.
4. Teste de isolamento entre duas pessoas/instâncias (#204).
5. Terminação TLS do nó de referência para emitir o cookie com `Secure`.
6. Execução com provider real autorizado (Codex/Anthropic), com orçamento e perfil dedicados.
7. Execução dos runners nativos e do smoke de assinatura fora deste ambiente (#120).
8. Piloto de 7 dias com 5 pessoas — **não** simulado nesta execução.

Limitação técnica registrada: no Windows, o encerramento de descendentes do CLI é feito por varredura da árvore de PIDs a partir do callback de cancelamento (o `Start` pertence ao SDK, o que impedia armar um job object sem corrida de dados detectada por `-race`). Um processo que se desliga da árvore escapa — a mesma limitação do grupo POSIX. O job object sem corrida está implementado no IAPro-SDK (PR #19), onde o SDK é dono do `Start`, e passa a valer quando o pin do Calango for atualizado após o merge.

Limitação de empacotamento: `deploy/Dockerfile.node` compila o binário a partir do contexto; os assets do Web são gitignorados, então a imagem só embute a UI real quando `npm run web:build` roda antes do build Docker. Os workflows de imagem já fazem isso; um `docker build` a partir de clone limpo, sem esse passo, entrega a página de placeholder.

## 9. Próximas atividades estritamente necessárias para o piloto

1. ~~Mergear o PR #214 em `develop`~~ — **feito** (`2303e5d`); o #213 foi fechado como superado.
2. ~~Revogar o dispositivo `web` no logout e no prune, podar entradas do `failureLimiter` e registrar o limite de 256 KiB~~ — **feito** no #223 (`c1271f7`).
3. Rodar o E2E Web com navegador real e anexar as evidências de #188.
4. Capturar os screenshots de #175 e obter o aceite de styleguide.
5. Provisionar o nó de referência com TLS e validar o cookie `Secure` + CSP com domínio fixo.
6. Fechar o isolamento por participante com duas instâncias e teste negativo.
7. Integrar o PR do IAPro-SDK e atualizar o pin do Calango após o merge do SDK.
8. Executar uma sessão autorizada com provider real e registrar custo/consumo sanitizado.


## 10. Reconciliação do repositório (branch, worktree e resgate)

**Estado do `origin`:** restam apenas `main` e `develop`. Foram removidas 59 branches remotas já mergeadas ou superadas, depois de uma auditoria que comparou, arquivo a arquivo, o conteúdo de cada branch com o histórico da `develop`. As cópias dos ponteiros ficaram em um bundle local (`/tmp/opencode/calango-remote-backup-20261130.bundle`) e em `/tmp/opencode/calango-remote-backup-post-merge-20261130.bundle`.

**Branches locais:** 40 → 3 (`develop`, `main` e `salvage/main-local-20261130`, que guarda o estado que estava solto no checkout). As demais foram removidas depois de conferir, com `git rev-list <branch> --not --all`, que nenhuma tinha commit exclusivo.

**Worktrees:** o checkout principal saiu de `main` sujo e passou para `develop` limpo (`/projetos/kiver/calango` @ `2557e23` → `5c3e0a1`); 24 entradas de worktree mortas foram podadas e os worktrees de trabalho foram removidos no fim.

**Resgate do estado solto:** as 16 modificações não commitadas do checkout principal foram preservadas em `salvage/main-local-20261130` e reavaliadas arquivo a arquivo contra a `develop`. O que já tinha entrado por outra via foi descartado (leitura de volta do agente, `MkdirAll` do home do Maestro, correção do log do agendador, classificação de "modelo não suportado" feita pelo SDK) e o bump de `vite` foi deixado de fora, por ser ruído de dependência. O que era único entrou na branch de resgate: código de erro `model_not_supported`, tolerância a aviso do npm na consulta de versões e asserções de conta devolvida na criação e substituição de agente.

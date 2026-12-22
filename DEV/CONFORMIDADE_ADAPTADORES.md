# Conformidade dos adaptadores de IA (issue #117, recorte #53)

Este documento fixa o contrato comum exercitado pelos adaptadores de modelo
do Calango e mostra onde cada item está provado. O código do contrato está em
`internal/conformance`; a decisão de fallback não é reimplementada no host: ela
é delegada ao IAPro-SDK (`routing.CanAdvanceChain`).

Adaptadores efetivos hoje:

| Adaptador | Onde | Natureza |
|---|---|---|
| Codex (CLI `codex exec --json`) | `internal/harness/codex.go` | CLI nativo, JSONL, com comandos e MCP por turno |
| Anthropic (Messages API) | `internal/anthropic/anthropic.go` | API HTTP, SSE, texto direto, sem ferramentas |
| Claude Code (CLI `claude -p --output-format stream-json`) | `internal/harness/claude.go` | CLI nativo, JSONL fresh single-shot, home isolado, MCP por turno |

Claude Code foi adicionado em #110 (PR #352) com o mesmo contrato (disponibilidade por hint local de credenciais, fresh exec sem resume, usage whole-tree do SDK, cancelamento por process group, MCP via config 0600). OpenCode (#111) e Antigravity (#112) seguem bloqueados no SDK (ver comentários das issues).

## Contrato comum

| Item | O que é provado | Anthropic | Codex |
|---|---|---|---|
| Disponibilidade | provider ausente/CLI ausente falha antes de qualquer requisição | `TestCompleteMissingKeyMakesNoRequest` | `TestCodexNotInstalledIsAFailureBeforeDispatch`, `TestCodexSignedOutIsAFailureBeforeDispatch` |
| Autenticação | credencial recusada não é falha transitória e não habilita fallback | `TestAuthenticationFailureDoesNotEnableFallback` | `TestCodexSignedOutIsAFailureBeforeDispatch` |
| Eventos | payload incompleto, duplicado, conflitante e fora de ordem | `TestProtocolFixtures`, `TestDuplicateDeltaIsForwardedVerbatim`, `TestIncompletePayloadFails` | `TestCodexProtocolFixtures` |
| Streaming | texto na ordem do provider, uma vez por evento | `TestProtocolFixtures` | `TestCodexProtocolFixtures` |
| Uso | tokens medidos diferenciados de estimados; estimativa nunca vira zero silencioso | `TestUsageConformance`, `TestProtocolFixtures` | `TestCodexProtocolFixtures`, `TestCodexMissingTerminalUsageIsEstimated` |
| Erros | rede, 429 e 5xx são indisponibilidade do provider | `TestUnavailableBeforeOutputEnablesFallback` | `TestCodexFailureAfterDispatchNeverFallsBack` |
| Cancelamento | cancelamento encerra a tentativa e impede nova tentativa | `TestCancellationStopsTheStream` | `TestCodexCancellationNeverFallsBack`, `TestCodexCancellationStopsDescendants` |
| Fallback | só antes da saída de texto, sem efeitos possíveis e sem cancelamento | `internal/conformance` + `internal/conversations` | `internal/conformance` + `internal/conversations` |
| Orçamento | a estimativa é reservada antes do despacho e recusada quando excede o saldo; a reserva é liberada e a estimativa cobrada quando o provider falha | `TestCallRefusesBeforeProviderWhenEstimateExceedsRemainingBudget`, `TestCallChargesEstimateWhenProviderFailsAndReleasesReservation` | mesmo caminho do gateway (`internal/gateway`) |
| Uso medido vs estimado | tokens medidos e estimados são distinguíveis no ledger; a estimativa nunca vira zero silencioso | `TestUsageConformance`, `TestCallMarksEstimatedTokensAsEstimatedCost`, `TestCallChargesTheEstimateWhenTheProviderReportsNothing` | `TestCodexMissingTerminalUsageIsEstimated`, `TestCodexPartialTurnDoesNotSucceedOrUnderreportUsage` |
| Permissões | escrita exige grant e aprovação; negada não executa; grant revogado impede a escrita | `TestWriteGrantRoutesWritesThroughApproval`, `TestDeniedWriteReturnsRefusalAndDoesNotRun`, `TestRevokedGrantPreventsApprovedConnectorWrite` | o gateway MCP é por turno; o CLI nativo não passa pelo gateway (limite declarado no ADR 0021) |
| Limite de admission | a liberação da reserva só ocorre depois da quiescência do turno | `TestAdmissionRunsAfterBudgetAndBeforeLedgerFinalization`, `TestAdmissionFinishRequiresQuiescence` | mesmo caminho do gateway (`internal/gateway`, `internal/providers`) |

Os itens de orçamento, permissões e admission não são properties do adapter:
valem para qualquer provider porque o gateway e o gateway MCP são o caminho
único. Por isso a prova fica nos pacotes que os implementam, e não em uma
cópia por adapter.

## Fixtures

As fixtures são sanitizadas e versionadas por protocolo:

- `internal/anthropic/testdata/messages/*.sse` — protocolo Messages (SSE):
  completo, sem `message_stop`, eventos duplicados, delta duplicado, eventos
  fora de ordem.
- `internal/harness/testdata/codex/*.jsonl` — protocolo JSONL do `codex exec`:
  completo, mensagem duplicada, id duplicado com texto diferente, threads
  conflitantes, evento fora de ordem, payload malformado, turno sem evento
  terminal, turno com falha.

O conjunto é versionado no repositório: cada protocolo tem o seu diretório
próprio, e o diretório é o ponto de extensão quando o provider publica uma
versão nova do protocolo. As fixtures descrevem o formato **atual** do
protocolo; uma versão diferente do schema exige um conjunto novo, com o
nome do diretório anterior preservado para comparação.

Nenhuma fixture contém dado real, credencial ou saída de provider. Os valores
de token, texto e identificador são sintéticos (`synthetic`, `message-1`).

## Execução na CI

A suíte roda para cada adaptador sem credenciais: os testes de
`internal/anthropic`, `internal/harness` e `internal/conformance` entram em
`go test ./...`, executado pelo workflow `ci` e pela matriz nativa
(`go test ./... -race`) em Linux, Windows e macOS. Os providers são
substituídos por servidor local (Anthropic) e binário falso (Codex), então
nenhuma chamada real, nenhuma chave e nenhum orçamento externo é usado.

A homologação contra Codex e Anthropic reais é separada e autorizada
(#53, #201): exige credencial dedicada, orçamento explícito e perfil
dedicado. Nada na suíte automática equivale a essa execução.

### O contrato é executável

`internal/conformance/contract_test.go` liga este documento ao código:

- todo teste nomeado aqui precisa existir na árvore; renomear ou apagar um
  teste quebra a suíte em vez de deixar o documento afirmar cobertura
  inexistente;
- o documento precisa ter uma linha para cada item do contrato
  (disponibilidade, autenticação, eventos, streaming, uso, erros,
  cancelamento, fallback, orçamento e permissões);
- as fixtures de cada protocolo precisam existir, cobrir os casos de borda
  (completo, incompleto, duplicado, fora de ordem) e não conter credencial;
- o documento precisa declarar a homologação real como não executada e a
  suíte automática como sem credenciais.

## Limitações conhecidas

1. **Delta duplicado no Messages API:** o protocolo não carrega identidade de
   evento, então um delta repetido é repassado verbatim. O adaptador não
   adivinha, para não descartar texto legítimo. A validação com provider real
   fica na homologação autorizada.
2. **Ordem de eventos no Codex:** quem valida a ordem é o decoder do IAPro-SDK.
   O host consome o contrato e não reimplementa parsing.
3. **Descendentes no Windows:** a limpeza do turno usa o job object do
   IAPro-SDK (`providers/process`, `Options{ProcessGroup: true}`), com o CLI
   iniciado suspenso e atribuído ao job antes de ser retomado. Para o comando
   que não é turno (`codex login status`), a limpeza ainda é a do host, por
   PID pai dentro do callback de cancelamento do `os/exec`. Processo que se
   desliga da árvore ou sai do grupo fica fora do alcance, como no POSIX.
   Ambas as mecânicas têm teste na matriz nativa (#120).
4. **Homologação real:** nada aqui equivale a execução contra Codex ou
   Anthropic reais. Requer credencial autorizada, orçamento explícito e perfil
   dedicado; não foi executada.

## Relação com o IAPro-SDK

O pacote `internal/conformance` delega ao SDK o vocabulário de desfecho e a
regra de cadeia (`providers/conformance`), e o SDK é o dono da mecânica de
processo (`providers/process`). As propostas ao SDK e o estado de cada uma
estão em `DEV/SDK_PATCH_PROPOSALS.md`. O pin consumido segue
`github.com/IAPro-Community/IAPro-SDK v0.0.0-20261220025351-5ba01c737781`, resolvido externamente e conferido por `go mod verify`, sem replace/workspace. O pin028ae3a56c48 nos registros antigos é histórico; o pin imutável atual não certifica provider real ou paridade integral Nexus.

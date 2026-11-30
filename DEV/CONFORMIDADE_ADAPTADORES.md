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

Nenhum outro provider tem adaptador no core. Adaptadores futuros (#110–#112,
#127) não são gate do v0.2.0.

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

## Fixtures

As fixtures são sanitizadas e versionadas por protocolo:

- `internal/anthropic/testdata/messages/*.sse` — protocolo Messages (SSE):
  completo, sem `message_stop`, eventos duplicados, delta duplicado, eventos
  fora de ordem.
- `internal/harness/testdata/codex/*.jsonl` — protocolo JSONL do `codex exec`:
  completo, mensagem duplicada, id duplicado com texto diferente, threads
  conflitantes, evento fora de ordem, payload malformado, turno sem evento
  terminal, turno com falha.

Nenhuma fixture contém dado real, credencial ou saída de provider.

## Limitações conhecidas

1. **Delta duplicado no Messages API:** o protocolo não carrega identidade de
   evento, então um delta repetido é repassado verbatim. O adaptador não
   adivinha, para não descartar texto legítimo. A validação com provider real
   fica na homologação autorizada.
2. **Ordem de eventos no Codex:** quem valida a ordem é o decoder do IAPro-SDK.
   O host consome o contrato e não reimplementa parsing.
3. **Descendentes no Windows:** a limpeza usa grupo de processos (POSIX). No
   Windows a árvore é percorrida por PID pai dentro do callback de
   cancelamento do `os/exec`, com teste próprio na matriz nativa (#120);
   processo que se desliga da árvore fica fora do alcance, como no POSIX.
4. **Homologação real:** nada aqui equivale a execução contra Codex ou
   Anthropic reais. Requer credencial autorizada, orçamento explícito e perfil
   dedicado; não foi executada.

## Relação com o IAPro-SDK

O pacote `internal/conformance` delega a regra de cadeia ao SDK. As mudanças
genéricas propostas ao SDK (limpeza de descendentes em `providers/process`,
contrato de conformidade compartilhado, contagem de uso monotônica) estão
descritas em `DEV/SDK_PATCH_PROPOSALS.md`. O pin consumido segue
`github.com/IAPro-Community/IAPro-SDK v0.0.0-20261127235909-94e05c07c1e8`.

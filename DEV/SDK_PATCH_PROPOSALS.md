# Patch proposto ao IAPro-SDK (Subagente C, v0.2.0)

## Pin consumido pelo Calango

```
github.com/IAPro-Community/IAPro-SDK v0.0.0-20261201014408-028ae3a56c48
```

- Commit: `028ae3a56c48` (PR #244 do Calango, bump do SDK para a fundação
  Git/worktrees).
- Pin anterior: `v0.0.0-20261130203255-7ff06ee54388` (PR #235 do Calango).
  As Propostas 1 e 2 continuam integradas e disponíveis neste pin.
- Origem: módulo Go imutável; o fonte não é vendorizado. `third_party/iapro-sdk/`
  guarda apenas `LICENSE` e `NOTICE`, como exige o `NOTICE` do Calango.
- O repositório `/projetos/IAPro-SDK` foi somente lido nesta execução: nada foi
  alterado, commitado ou publicado lá.

## Estado das propostas

| Proposta | Situação |
|---|---|
| 1 — limpeza de descendentes no cancelamento | **Integrada** desde o pin `7ff06ee54388` (`providers/process`, `Options{ProcessGroup}`), presente em `028ae3a56c48` |
| 2 — contrato de conformidade compartilhado | **Integrada**: o SDK publica `providers/conformance`; `internal/conformance` já delega o vocabulário a ele |
| 3 — eventos de uso monotônicos no parser de streaming | Em aberto: o host mantém a contagem monotônica no adaptador Anthropic |
| 4 — grupo de processos para comandos que não são turno | Em aberto (abaixo) |

## Proposta 1 — limpeza de descendentes no cancelamento (genérica) — integrada

**Onde:** `providers/process/run.go` (SDK).

**Por que é do SDK:** a morte de descendentes é lógica genérica de execução de
CLI, igual a `runtime.EnvSet` e ao decoder de JSONL. O host decide a política
(lançamento, sandbox, aprovação), mas a mecânica de matar o grupo de
processos pertence à biblioteca que executa o processo.

**Estado no Calango:** **integrada no SDK**. O pin
`v0.0.0-20261130203255-7ff06ee54388` traz `providers/process` com
`Options{ProcessGroup: true}`: grupo de processos no POSIX e **job object**
no Windows, com o CLI iniciado suspenso e atribuído ao job antes de ser
retomado, o que fecha a corrida de criação de filhos. O pin
`v0.0.0-20261201014408-028ae3a56c48` mantém a mesma interface pública.

O host consome a opção pública no runner de turno
(`internal/harness/codex.go`, `Complete`) e não mantém uma segunda
implementação desse caminho. O comportamento está provado por teste com
controle negativo (`internal/harness/codex_descendants_test.go`,
`internal/harness/process_group_windows_test.go`): sem o grupo de processos,
o processo filho sobrevive ao cancelamento.

**Restante:** o runner do SDK só expõe `ProcessGroup` para turnos de
modelo. O comando `codex login status` (que o SDK executa por um caminho
próprio) ainda cancela pelo callback do host
(`internal/harness/process_group_unix.go` e `process_group_windows.go`).
Proposta 4 abaixo.

**Esboço do patch:**

```go
// RunOptions are the optional process behaviors of a structured CLI run.
type RunOptions struct {
	// ProcessGroup puts the command in its own process group (POSIX). A
	// canceled run then kills the CLI and every process it spawned.
	ProcessGroup bool
}

// RunWithOptions is Run with explicit process behaviors.
func RunWithOptions(ctx context.Context, launch Launch, prompt string, decoder Decoder, opts RunOptions) (providers.RunResult, error) {
	// ... hoje: cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.WaitDelay
	// novo: se opts.ProcessGroup, configurar Setpgid no SysProcAttr e
	// substituir cmd.Cancel por uma função que mata o grupo inteiro.
}
```

Pontos de atenção para o SDK:

1. `cmd.Cancel` do `exec.CommandContext` mata apenas o processo direto. O SDK
   precisa de uma opção explícita, porque o comportamento muda conforme a
   política do host.
2. A limpeza de descendentes no Windows exige job object; a implementação
   precisa manter o caminho POSIX e declarar a limitação no Windows.
3. A mudança precisa manter `Run` como hoje (compatibilidade) e o teste de
   controle negativo junto.

## Proposta 2 — contrato de conformidade compartilhado (genérico) — integrada

**Onde:** pacote `providers/conformance` no SDK.

**Por que é do SDK:** a issue #117 pede um contrato de testes comum para os
adaptadores de IA e proíbe duplicar a suíte do SDK.

**Escopo:** o vocabulário de desfecho (`succeeded`,
`failed_before_output`, `failed_after_output`, `canceled`, `auth_failed`,
`unavailable`) e a avaliação da fronteira de cadeia por
`routing.CanAdvanceChain`. O pacote do SDK é pequeno e sem política de host.

**Estado no Calango:** **integrada** desde o pin `7ff06ee54388`, mantida em
`028ae3a56c48`.
`internal/conformance` delega o vocabulário e a decisão ao SDK
(`sdk.Outcome`, `sdk.Evidence.FallbackAllowed`) e não reimplementa regra
nenhuma. A suíte de adapters do host consome esse contrato; a verificação
de que o documento de conformidade e o código não divergem é do host e roda
na CI (`internal/conformance/contract_test.go`).

## Proposta 3 — eventos de uso monotônicos no parser de streaming

**Onde:** adaptadores de streaming que traduzem contadores cumulativos
(ex.: Messages API do Anthropic).

**Observação:** o adaptador do Calango já trata a contagem como monotônica
(`internal/anthropic/anthropic.go`): um evento repetido ou fora de ordem não
reduz a medição. Se o SDK passar a oferecer adaptadores de streaming com o
mesmo contrato, essa regra deve ficar lá, e o host passa a consumi-la.

**Estado:** não bloqueia o v0.2.0; registrado para a próxima onda de adapters.

## Proposta 4 — grupo de processos também nos comandos que não são turno

**Onde:** `providers/process` e `providers/codex` (SDK).

**Por que é do SDK:** a mecânica de matar a árvore de processos já é do SDK
(Proposta 1). O que falta é a mesma opção no caminho de `codex login status`,
que o SDK executa por um runner próprio e que hoje não recebe
`Options{ProcessGroup}`.

**Escopo sugerido:** `providers/codex.CheckLoginStatus` (e qualquer outro
comando de curta duração) deveria aceitar a mesma opção de grupo de
processos, para que o host possa remover
`internal/harness/process_group_unix.go` e
`internal/harness/process_group_windows.go` por completo.

**Estado no Calango:** em aberto. O host mantém o mínimo para esse caminho
(comentário apontando para esta proposta), como autoriza a regra 3 de
`DEV/REGRAS_SDK_NEXUS.md`. O risco é baixo: `codex login status` não cria
descendentes na prática, e o callback do host encerra o processo direto.

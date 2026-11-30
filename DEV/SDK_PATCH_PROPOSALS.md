# Patch proposto ao IAPro-SDK (Subagente C, v0.2.0)

## Pin consumido pelo Calango

```
github.com/IAPro-Community/IAPro-SDK v0.0.0-20261127235909-94e05c07c1e8
```

- Commit: `94e05c07c1e8` (SDK #12, conforme `DEV/OVERNIGHT_MVP.md`).
- Origem: módulo Go imutável; o fonte não é vendorizado. `third_party/iapro-sdk/`
  guarda apenas `LICENSE` e `NOTICE`, como exige o `NOTICE` do Calango.
- O repositório `/projetos/IAPro-SDK` foi somente lido nesta execução: nada foi
  alterado, commitado ou publicado lá.

## Proposta 1 — limpeza de descendentes no cancelamento (genérica)

**Onde:** `providers/process/run.go` (SDK).

**Por que é do SDK:** a morte de descendentes é lógica genérica de execução de
CLI, igual a `runtime.EnvSet` e ao decoder de JSONL. O host decide a política
(lançamento, sandbox, aprovação), mas a mecânica de matar o grupo de
processos pertence à biblioteca que executa o processo.

**Estado no Calango:** enquanto o SDK não integra, o host aplica a mesma regra
em `internal/harness/process_group_unix.go` e `process_group_windows.go`. O
comportamento está provado por teste com controle negativo
(`internal/harness/codex_descendants_test.go`): sem o grupo de processos, o
processo filho sobrevive ao cancelamento.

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

## Proposta 2 — contrato de conformidade compartilhado (genérico)

**Onde:** novo pacote `providers/conformance` no SDK.

**Por que é do SDK:** a issue #117 pede um contrato de testes comum para os
adaptadores de IA e proíbe duplicar a suíte do SDK. Enquanto o contrato
mora no host (`internal/conformance`), cada consumidor do SDK escreve o seu.

**Escopo sugerido:** o vocabulário de desfecho (`succeeded`,
`failed_before_output`, `failed_after_output`, `canceled`, `auth_failed`,
`unavailable`) e a avaliação da fronteira de cadeia por
`routing.CanAdvanceChain`. O pacote do SDK deve ser pequeno e sem política de
host.

**Estado no Calango:** `internal/conformance` já existe e delega a decisão ao
`routing.CanAdvanceChain` do SDK. Quando o SDK publicar o pacote, o host
pode delegar o vocabulário sem mudar os testes de adaptador.

## Proposta 3 — eventos de uso monotônicos no parser de streaming

**Onde:** adaptadores de streaming que traduzem contadores cumulativos
(ex.: Messages API do Anthropic).

**Observação:** o adaptador do Calango já trata a contagem como monotônica
(`internal/anthropic/anthropic.go`): um evento repetido ou fora de ordem não
reduz a medição. Se o SDK passar a oferecer adaptadores de streaming com o
mesmo contrato, essa regra deve ficar lá, e o host passa a consumi-la.

**Estado:** não bloqueia o v0.2.0; registrado para a próxima onda de adapters.

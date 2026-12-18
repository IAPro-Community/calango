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
| 5 — geração assíncrona de uma imagem | Proposta de contrato para [Calango #286](https://github.com/IAPro-Community/calango/issues/286); sem implementação ou provedor homologado |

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

## Proposta 5 — uma imagem PNG com limite de gasto e retomada

**Estado: refinamento, não implementada.** A primeira prova é uma imagem para
um único projeto. Não inclui vídeo, lote, fallback entre contas ou publicação.
O pin `028ae3a56c48` descreve um [contrato compartilhado de provedores e
custos](https://github.com/IAPro-Community/IAPro-SDK/blob/028ae3a56c48849385cd5a83be6e0f89d514a495/README.md),
não uma integração de geração de imagem homologada. Não converter imagem em
tokens fictícios para reutilizar `internal/gateway.Request.MaxOutputTokens`.

**Fronteira proposta.** O SDK padroniza a consulta de capacidade por
conta/modelo, a cotação com moeda e validade, submissão de uma unidade, consulta
do estado e obtenção do resultado. O adaptador declara separadamente se admite
chave idempotente, consulta por chave após perda da resposta e cancelamento.
O host autentica o titular, vincula agente e projeto, aplica aprovação e
orçamento, mantém as credenciais no cofre e persiste intenção, recibo,
reserva e arquivo. O SDK não recebe o banco do host; o cliente não recebe
credenciais do provedor. Nenhuma chamada de rede para testar o contrato inicial.

| Etapa | Regra do host e evidência necessária |
|---|---|
| Preparar | Exigir titular/projeto autorizados, modelo com saída PNG, quantidade 1 e dimensão admitida. Criar intenção única por titular, projeto e chave do cliente. Repetição do mesmo pedido devolve a mesma intenção; parâmetros diferentes com a mesma chave são conflito. |
| Confirmar | Mostrar conta/modelo, finalidade, dimensão, moeda e teto no pedido de aprovação. Vincular cotação, validade, limite e parâmetros à mesma fotografia imutável da ação. Recusar cotação sem teto verificável. Negativa ou expiração antes do despacho nunca invoca o provedor. |
| Reservar e despachar | No host, conferir autorização e orçamento disponíveis na admissão; reservar o teto em unidades inteiras e gravar a tentativa antes da chamada. Decisões concorrentes não podem autorizar a mesma verba duas vezes. |
| Recuperar | Se o processo cair depois do possível envio, reconciliar pelo mesmo identificador. Sem prova de não admissão ou idempotência válida no provedor, preservar reserva e marcar `outcome_unknown`, sem reenviar nem trocar conta. Cancelamento solicitado não é estorno. |
| Guardar e liquidar | Validar formato por decodificação limitada, dimensão, tamanho em bytes e SHA-256. Gravar sob ID opaco privado; só liberar referência após persistência do conteúdo. Uma falha de gravação deve retomar a mesma saída, nunca gerar novamente. Liquidar uma só vez por recibo; valor final não comprovado é desconhecido, não zero. |

**Primeiro teste de contrato (fake determinístico, sem rede).** Usar dois
titulares, dois projetos e uma única conta de teste. Fixar cotação de 100
micro-USD, orçamento 150 e PNG pequeno conhecido. Dois pedidos diferentes e
concorrentes não reservam 200; a repetição de um pedido admitido retorna o
mesmo job. Uma decisão negativa faz zero submissões. Injetar queda antes do
envio, após aceitação sem resposta e após gravação dos bytes antes do commit.
Em cada retomada verificar estado, número de submissões, reservas, recibos e
digest baixado. Com consulta por chave: reconciliar e liquidar uma vez; sem
consulta nem idempotência: não reenviar, não liberar a reserva e permitir
conciliação explícita. Negar acesso entre titulares e entre projetos mesmo com
o ID correto; recusar saída inválida ou acima do limite, sem registrar prompt,
segredo ou URL temporária.

**Ordem para habilitar.** Rever esta fronteira com os mantenedores do SDK e
definir responsável; implementar primeiro o contrato e sua conformidade no
SDK e adotar um pin testado. Antes de expor a ação, comprovar isolamento de
projeto (#82), aprovação (#54), custo e teto (#53, #60) e autorização/retenção
do arquivo (#107). A integração do host precisa demonstrar o fluxo pelo
Desktop (solicitar, aprovar, reiniciar e reabrir a imagem). A homologação real
é separada: modelo, conta de teste e limite aprovados, uma imagem, recibo e
artefato verificados. Esta proposta não cria API, não habilita cobrança e não
constitui aceite da #286.

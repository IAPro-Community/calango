# Baseline de performance reproduzível (issue #126)

Este documento descreve como medir e como interpretar o baseline de performance
do daemon Calango. Nenhum número é inventado: o script imprime somente
valores medidos na máquina que executou a medição, junto com o ambiente.

## Como medir

```bash
# build + medição (usa o cache Go do ambiente; em máquinas com cache root
# defina GOCACHE para um diretório gravável)
GOCACHE=/tmp/opencode/gocache GOFLAGS=-buildvcs=false \
  node scripts/performance-baseline.mjs --samples 30 --out baseline.json

# medir um binário já construído
node scripts/performance-baseline.mjs --bin ./calango --samples 30
```

O script:

1. compila `cmd/calango` com `-trimpath` (ou usa `--bin`);
2. sobe o daemon com `CALANGO_DATA_DIR` descartável e uma chave de cofre
   aleatória — sem dado real, sem credencial, sem provider;
3. mede o **cold start**: do spawn do processo até o primeiro `/healthz` com
   HTTP 200;
4. mede a **latência do endpoint trivial** (`/healthz`): p50 e p95 por
   nearest-rank sobre N amostras (padrão 50);
5. mede a **memória RSS de pico** do processo (`VmHWM` no Linux, `ps rss` nos
   demais sistemas) e o **tamanho do binário** em bytes;
6. mede o **tempo de CPU** consumido pelo processo (`/proc/<pid>/stat` no Linux,
   `ps -o time=` nos demais, `null` onde a plataforma não expõe) e o **tamanho
   do banco** (soma dos arquivos do data dir, incluindo journal e WAL);
7. mede os **cenários autenticados** que tocam o SQLite:
   `POST /v1/provider-accounts` (uma conta, sem credencial), escritas de
   `POST /v1/agents`, `POST /v1/conversations` e a leitura de
   `GET /v1/agents` e `GET /v1/conversations/{id}/messages`, com p50 e p95 de
   cada um;
8. mede **tarefas paralelas**: requisições `GET /v1/agents` simultâneas, com o
   tempo total da janela e a distribuição de latência por requisição;
9. mede um **turno completo**: envia uma mensagem, acompanha o WebSocket de
   eventos e mede o instante do primeiro `run.step` de texto (o primeiro token
   que o cliente vê) e o instante de `run.finished`. O provider é um servidor
   local que fala o protocolo de Messages (`/v1/messages` com SSE), apontado
   pelo daemon por `CALANGO_ANTHROPIC_BASE_URL`, que só aceita loopback.
   A chave no cofre é um valor descartável e a resposta nunca sai da máquina;
10. mede a **reconexão**: abre o WebSocket de eventos, fecha e abre de novo,
    medindo o segundo handshake;
11. imprime um JSON com ambiente (sistema, Node, Go, SHA do commit, CPU),
    hash SHA-256 do binário e todas as medições.

O arquivo JSON é a evidência: ele deve ser anexado à issue junto com o
ambiente. Medições de máquinas diferentes não são comparáveis entre si.

O benchmark não chama provider real: isso exigiria credencial e custaria
orçamento, e um número fabricado não seria reproduzível. O turno com provider
fake, o primeiro token e a conversa longa são medidos pelo benchmark Go
descrito abaixo.

## Cenários de turno (benchmark Go, provider fake)

`internal/conversations/bench_test.go` mede o caminho real do turno — SQLite
em memória, gateway, ledger, eventos e serviço de conversas — com um provider
fake em processo. Nada vaza para a rede e nenhum token é gasto.

```bash
GOCACHE=/tmp/opencode/gocache GOFLAGS=-buildvcs=false \
  go test ./internal/conversations/ -run '^$' \
  -bench 'Benchmark(FirstToken|FirstTokenAdapter|LongConversation|ParallelTurns)$' -benchtime=50x
```

- `BenchmarkFirstToken`: do `SendMessage` até o evento `run.step` de texto
  chegar ao assinante (é o que o cliente vê como primeiro token).
- `BenchmarkFirstTokenAdapter`: o mesmo primeiro token, mas pelo adaptador
  Anthropic real sobre HTTP e SSE contra um servidor local — cobre serialização
  do pedido, leitura do stream e contagem de tokens do adaptador.
- `BenchmarkLongConversation`: um turno depois de 100 trocas (200 mensagens
  gravadas), para que a carga do histórico apareça na medição.
- `BenchmarkParallelTurns`: três turnos admitidos ao mesmo tempo na mesma
  conversa (limite padrão de paralelismo), dividido por turno.
- `TestTurnLatencyBudget`: gate de regressão com orçamento folgado (2 s para o
  primeiro token e 2 s para o turno em conversa longa). O valor local é de
  milissegundos, então o gate só dispara em travamento real, não em runner
  carregado.
- `TestRecordedTokens`: garante que os tokens reportados pelo provider chegam
  ao ledger, ou seja, que o caminho medido é o que cobra.
- `TestAdapterTokensRecorded`: o mesmo pelo adaptador Anthropic, com 12 tokens
  de entrada e 7 de saída no stream — prova que o valor gravado é o medido, não
  a estimativa.

Números locais (50 iterações, mesma máquina e mesmo commit da medição acima):

| Cenário | Valor |
|---|---|
| Primeiro token (evento de texto ao cliente) | 0,952 ms |
| Primeiro token pelo adaptador Anthropic (HTTP + SSE) | 1,074 ms |
| Turno em conversa longa (200 mensagens) | 1,0 ms |
| Turno paralelo (3 simultâneos, por turno) | 1,333 ms |

Os números variam entre execuções com a carga da máquina (o primeiro token
ficou entre 0,9 ms e 1,2 ms nas execuções locais); o que fica fixo é o
orçamento do gate, não o valor medido.

## Baseline local medido (não é homologação)

Medido em 30/11/2026 nesta máquina de desenvolvimento (Linux x64, AMD EPYC
7313, 8 vCPUs, Go 1.26.11 para compilar, Node 22.17.0) sobre o commit
`5eb33c2` da branch `overnight/c-sdk`:

| Métrica | Valor |
|---|---|
| Tamanho do binário | 21.865.111 bytes |
| Cold start até `/healthz` | 70 ms |
| Latência `/healthz` p50 | 0,731 ms |
| Latência `/healthz` p95 | 2,453 ms |
| RSS de pico | 23.772 KiB |

Medição mais recente, sobre a `develop` com o SDK `7ff06ee` (20 amostras,
mesma máquina):

| Métrica | Valor |
|---|---|
| Tamanho do binário | 22.739.983 bytes |
| Cold start até `/healthz` | 33 ms |
| Latência `/healthz` p50 / p95 | 0,764 ms / 2,042 ms |
| RSS de pico | 26.996 KiB |
| CPU do daemon durante a medição | 90 ms |
| Tamanho do banco após o cenário | 801.320 bytes |
| `POST /v1/agents` p50 / p95 | 1,225 ms / 1,540 ms |
| `GET /v1/agents` p50 / p95 | 1,567 ms / 3,276 ms |
| `POST /v1/conversations` p50 / p95 | 2,338 ms / 4,265 ms |
| `GET .../messages` p50 / p95 | 0,853 ms / 1,039 ms |
| 20 leituras em paralelo: janela total | 25,609 ms |
| Latência por leitura em paralelo p50 / p95 | 18,275 ms / 21,867 ms |
| Reconexão do WebSocket de eventos | 1,664 ms |

Medição com o cenário de turno completo, sobre a `develop` no commit
`d485c900` (10 amostras, mesma máquina):

| Métrica | Valor |
|---|---|
| Cold start até `/healthz` | 45 ms |
| Primeiro token no daemon (do `POST` da mensagem ao `run.step` de texto) | 10,594 ms |
| Turno completo (`run.finished`) | 11,448 ms |
| Latência `/healthz` p50 / p95 | 1,270 ms / 5,362 ms |
| RSS de pico | 25.188 KiB |

O primeiro token aqui é o caminho inteiro — fila do run, gateway, adaptador
Anthropic, HTTP, SSE e WebSocket de eventos — por isso é ordens de grandeza
maior que o benchmark Go, que mede o mesmo caminho sem HTTP nem disco.

Uma medição anterior, com o go-sdk MCP v1.4.1, mediu 21.390.474 bytes, 122 ms
de cold start, p50 0,722 ms, p95 16,585 ms e 23.212 KiB de RSS no mesmo
ambiente: o p95 varia bastante com a carga da máquina, o que é exatamente o
motivo de a medição registrar o ambiente e o hash do binário.

Estes números valem para esta máquina e esta build. Servem de referência de
comparação, não de promessa de desempenho: o p95 depende da carga da máquina
e o cold start inclui a abertura do banco e do cofre local.

## Automação na CI

O job `performance-baseline` do workflow `ci-nativa` roda o mesmo script nas
plataformas Linux, Windows e macOS e publica o JSON como artefato. O job é
`continue-on-error` e não entra no gate: medições de runner não são
homologação de performance.

## O que ainda falta para fechar #126

- **Primeiro token contra provider real:** o caminho inteiro já é medido — no
  benchmark Go, pelo adaptador Anthropic sobre HTTP e SSE contra um servidor
  local, e no daemon completo com o servidor local apontado por
  `CALANGO_ANTHROPIC_BASE_URL`. Falta a medição ponta a ponta com um provider
  real, que exige credencial, orçamento e autorização; nada no repositório
  pode fabricar esse número.
- **Tokens estimados:** o caminho é coberto por teste
  (`TestCallMarksEstimatedTokensAsEstimatedCost`,
  `TestCallChargesTheEstimateWhenTheProviderReportsNothing`),
  `TestRecordedTokens` cobre a gravação dos tokens medidos e
  `TestAdapterTokensRecorded` prova que o gravado pelo adaptador é o medido
  (12 de entrada e 7 de saída); a estimativa não tem medição de latência
  própria porque não muda o caminho.
- **Limiares de regressão em máquina controlada:** o gate local existe
  (`TestTurnLatencyBudget`), mas os limiares finos ainda dependem de uma
  segunda medição em máquina de referência. Até lá, o baseline serve para
  comparação; os números acima vêm de uma máquina com muita carga externa (o
  load average passou de 50 durante a medição), o que explica o p95 alto das
  leituras em paralelo.

## Plataformas

No Linux e no macOS, a limpeza de descendentes do CLI nativo usa grupo de
processos (POSIX). No Windows ela percorre a árvore de processos por PID pai:
o cancelamento encerra o CLI e, em seguida, cada processo abaixo dele
(`internal/harness/process_group_windows.go`). A limpeza roda no callback de
cancelamento do `os/exec`, que é o único ponto com acesso ordenado ao
processo iniciado pelo IAPro-SDK. O script mede RSS via `/proc` no
Linux e via `ps` no macOS; no Windows a medição de RSS não é exposta e o campo
sai como `null`, com a explicação em `notes`.

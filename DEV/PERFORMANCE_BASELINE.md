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
6. imprime um JSON com ambiente (sistema, Node, Go, SHA do commit, CPU),
   hash SHA-256 do binário e todas as medições.

O arquivo JSON é a evidência: ele deve ser anexado à issue junto com o
ambiente. Medições de máquinas diferentes não são comparáveis entre si.

## Baseline local medido (não é homologação)

Medido em 30/11/2026, nesta máquina de desenvolvimento (Linux x64, Go 1.26.11
para compilar, Node 22.17.0), sobre a branch `overnight/c-sdk`:

| Métrica | Valor |
|---|---|
| Tamanho do binário | 21.390.474 bytes |
| Cold start até `/healthz` | 122 ms |
| Latência `/healthz` p50 | 0,722 ms |
| Latência `/healthz` p95 | 16,585 ms |
| RSS de pico | 23.212 KiB |

Estes números valem para esta máquina e esta build. Servem de referência de
comparação, não de promessa de desempenho: o p95 depende da carga da máquina
e o cold start inclui a abertura do banco e do cofre local.

## Automação na CI

O job `performance-baseline` do workflow `ci-nativa` roda o mesmo script nas
plataformas Linux, Windows e macOS e publica o JSON como artefato. O job é
`continue-on-error` e não entra no gate: medições de runner não são
homologação de performance.

## O que ainda falta para fechar #126

- Cenários de primeiro token, conversa longa, tarefas paralelas e reconexão
  exigem provider fake e um cliente da API; dependem da instrumentação de
  streaming da Web (#205).
- p50/p95 de conversa longa, consumo de CPU e tamanho do banco ainda não têm
  cenário automatizado.
- Limiares de regressão dependem de uma segunda medição em máquina
  controlada; até lá, o baseline serve para comparação, não como gate.

## Pendência de plataforma

A limpeza de descendentes do CLI nativo usa grupo de processos (POSIX). No
Windows ela depende de job object e continua pendente de homologação na
matriz nativa (issue #120).

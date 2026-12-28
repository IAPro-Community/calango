# Fechamento técnico do candidato Linux — 28/12/2026

## Estado da integração

A missão integrou ao `develop` do Calango, por PRs com checks obrigatórios, o escopo Linux genérico (#446), o contrato explícito de pareamento (#447), a revogação de códigos no restart (#450), a regra de evidência de imagens (#451) e HTTPS no pareamento remoto (#449). Pop!_OS não exige tratamento separado do Linux genérico. As issues #430, #440, #441, #442 e #444 estão fechadas com evidências.

A #449 foi integrada em `80641a8dd676f7f47b90e0073f287200b8909863`. A proteção exige HTTPS para resgate remoto, mantém loopback direto local e reconhece TLS por proxy confiável.

## Inventário ao vivo

Na leitura de 28/12/2026 após integrar #449, o Calango tinha 87 issues abertas e nenhuma PR aberta. O IAPro-SDK tinha 12 issues abertas e uma PR draft (#37) aberta contra `main`. A classificação individual e os limites por issue/PR permanecem no [inventário operacional](STATUS.md); este relatório atualiza a fotografia do escopo Linux e registra as decisões recentes abaixo.

| Item | Classificação | Estado / evidência |
|---|---|---|
| Calango #440 | resolvida | TLS exigido remotamente; regressão e CI da PR #449 verdes; fechada após merge. |
| Calango #285 | validação humana Linux | Candidato x86_64 disponível; issue permanece aberta até homologação pessoal. |
| Calango #443 | fora do candidato desktop | Digest de imagens de serviço é requisito de container/deploy, distinto do pacote desktop. |
| Calango #72 / #188 | evidência externa/deploy | Guia exige imagem publicada no registry com digest imutável; build local/CI não encerra aceite de nó implantado. Deploy externo não realizado. |
| IAPro-SDK #37 | auditoria documental em draft | Aberta para `main`; sem promoção feita nesta missão. |
| IAPro-SDK #44 | resolvida e integrada | Merge em `main` em 20/12/2026; branch de trabalho `integration/overnight-linux` está no commit `acdcf596`. |

## Candidato Linux

Os instaladores internos estão em `CANDIDATO_LINUX_2026-12-28/`. Foram gerados pelo artifact `calango-linux-interno-nao-assinado-x64` da CI `52336213195`, a partir da cabeça da PR `88901280d2ec6d462ec5fb6eb79e4dea71b2e05d` (checkout sintético `ddddc067478bcc16b837649a3d0cf38f9141394e`). A PR foi integrada em `develop` como `80641a8dd676f7f47b90e0073f287200b8909863`. O `.deb`, AppImage e `ORIGEM.txt` validam por `SHA256SUMS`.

- `.deb`: `b6713cb117451ee01789f46ff5275cd5c5e7bf6acb4ce0073a508e2157ad5d68`
- AppImage: `9e6150a677028ae34e9d6c61568380fc107c861dd4a7c9fd63d9f83ebf5f2592`

## Testes e evidências

- Calango: API TLS focada com race; `go test -race ./... -count=1`; regressões de restart/auditoria/fail-closed; E2E Chromium/Electron 37/37; pacote `.deb`/AppImage validado na CI, incluindo checksum, payload, instalação/upgrade e extração.
- SDK: `go test -race -count=1 ./...` passou em `acdcf596`; CI da branch validou vet/test nativo Windows/macOS e race Linux. SDK #44 já foi integrado em `main`.
- PR #449: CI `52336213195` passou; `ci-nativa` `52336213270` passou com Windows/Ubuntu/macOS nativos e `ci-nativa-gate`. A baseline de performance macOS permaneceu na fila, sem ser check obrigatório.

## Homologação pessoal

1. Abrir `CANDIDATO_LINUX_2026-12-28/`.
2. Rodar `sha256sum --check SHA256SUMS`.
3. Instalar com `sudo apt install ./Calango-0.1.0-linux-amd64.deb` ou iniciar `./Calango-0.1.0-linux-x86_64.AppImage`.
4. Percorrer setup de conta/provedor, agente, conversa/histórico, streaming/cancelamento, rotinas, aprovações/conectores, limites, persistência e reinício no Linux; anotar falhas e versão/distribuição.
5. Registrar o aceite ou os defeitos na issue #285. Não encerrar #285 antes desse aceite manual.

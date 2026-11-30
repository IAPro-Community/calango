# ADR 0027 — Go mínimo 1.26 para o golang.org/x/net v0.62.0

Status: aceito pelo dono do projeto (decisão registrada na [issue #233](https://github.com/IAPro-Community/calango/issues/233)) · substitui a versão mínima de Go registrada no ADR 0026. A implementação permanece sujeita à CI, revisão independente e merge na develop.

## Contexto

O `govulncheck` na `develop` reporta 9 vulnerabilidades no módulo `golang.org/x/net@v0.55.0` (GO-2026-6866, GO-2026-6860, GO-2026-6617, GO-2026-6612, GO-2026-6611, GO-2026-6610, GO-2026-6603, GO-2026-5942 e demais do mesmo intervalo). Nenhuma é alcançável pelo código do Calango (`0 vulnerabilities in packages you import`), mas todas só corrigem em `golang.org/x/net ≥ v0.62.0`, e o `go.mod` desse módulo declara `go 1.26.0`. O projeto declara `go 1.25.0` (ADR 0026), então o upgrade exige subir o mínimo para Go 1.26.

O ADR 0026 já sinalizava essa pendência: "Subir a CI para uma versão suportada, mantendo o mínimo em 1.25, fica para uma decisão separada" — e o relatório da overnight (#193) registrou os advisories do `x/net` como "corrigidos em x/net ≥ v0.57 (exige Go 1.26 — decisão do dono)".

## Alternativas avaliadas

- **Ficar no x/net v0.55.0 e aceitar os advisories:** as 9 vulnerabilidades permanecem no grafo de dependências e em relatórios de ferramentas, mesmo sem caminho de chamada. Rejeitado: manter dívida conhecida sem necessidade.
- **Dar fork/patch local do x/net:** custo alto de manutenção para uma biblioteca oficial do Go. Rejeitado.
- **Subir o Go mínimo para 1.26 e o x/net para v0.62.0:** escolhido. O toolchain local já é go1.26.11 e a CI lê `go-version-file: go.mod`, então o custo é documental.

## Decisão

1. `go.mod` declara `go 1.26.0`; `golang.org/x/net` sobe para `v0.62.0` (indirect) e `golang.org/x/sys` para `v0.49.0` junto do tidy.
2. `deploy/Dockerfile.node` usa `FROM golang:1.26-alpine`.
3. CIs geral e nativa continuam lendo `go-version-file: go.mod` — sem mudança de workflow.
4. READMEs (en, es, pt-BR), `CONTRIBUTING.md`, guia de primeiros passos e os guias DEV passam a pedir Go 1.26+.
5. O `staticcheck@2025.1.1` fixado foi validado sob go1.26.11 antes do bump (`./...` limpo).

## Consequências

- Quem compila precisa de Go 1.26 ou mais novo; com `GOTOOLCHAIN=auto` (padrão) o toolchain certo é baixado sozinho.
- Com o Go 1.26 o projeto volta a estar dentro da janela de suporte do Go (duas versões mais recentes).
- O ADR 0026 passa a valer apenas como histórico da decisão de 1.25; a versão mínima vigente é a deste ADR.

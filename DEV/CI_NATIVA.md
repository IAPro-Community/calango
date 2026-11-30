# CI nativa — Linux, Windows e macOS

Issue #120. Workflow: `.github/workflows/ci-nativa.yml`. Complementa o workflow `ci` (quality-gate, lint, contratos, imagens e builds cruzados), que continua igual.

**Passar nesta CI não homologa Linux nem macOS.** A CI prova que o código compila, que os testes automatizados passam e que o daemon sobe e encerra em runners limpos de cada sistema. A homologação exige os gates manuais descritos no fim deste documento.

## Matriz

| Runner | Obrigatório | Go | Node |
|---|---|---|---|
| `ubuntu-latest` | sim | 1.26.0 (versão do `go.mod`) | 22.12.0 (piso de `engines.node`) |
| `windows-latest` | sim | 1.26.0 (versão do `go.mod`) | 22.12.0 |
| `macos-latest` | sim | 1.26.0 (versão do `go.mod`) | 22.12.0 |

Cada plataforma é um job `Nativo <runner>` com `fail-fast: false`: uma falha não cancela as outras, e o resultado de cada sistema fica visível. O campo `obrigatoria` da matriz permite rebaixar uma plataforma para informativa (`continue-on-error`) sem mexer no gate; hoje as três são obrigatórias.

## O que roda em cada sistema

1. `npm ci` com `ELECTRON_SKIP_BINARY_DOWNLOAD=1`.
2. `go test ./... -race -count=1 -json`, com `CGO_ENABLED=1` (o detector de corrida exige cgo; os três runners têm compilador C).
3. `npm run test:main -w apps/desktop`: compila o processo principal do Electron e roda os testes de `apps/desktop/test`.
4. `node scripts/daemon-smoke.mjs`: compila `cmd/calango` e verifica o ciclo de vida do daemon (detalhes abaixo).
5. `node --test scripts/signature-check.test.mjs`: verificação de assinatura, pulada sem artefato assinado.

O checkout desativa `core.autocrlf` para que o Windows receba os arquivos com LF, como nos outros sistemas.

### Job de baseline de performance

O job `performance-baseline` roda `node scripts/performance-baseline.mjs` nas três
plataformas e publica o JSON como artefato `performance-baseline-<runner>`. Ele
mede cold start, latência do endpoint trivial, RSS de pico e tamanho do
binário. É `continue-on-error` e não entra no gate `ci-nativa-gate`: medição de
runner não é homologação de performance. A metodologia está em
`DEV/PERFORMANCE_BASELINE.md`.

### Smoke do daemon

`scripts/daemon-smoke.mjs` é Node puro, sem shell específico de plataforma. Roda localmente com `node scripts/daemon-smoke.mjs` (compila com o Go do PATH) ou `node scripts/daemon-smoke.mjs --binary <caminho>`. Ele:

- cria um data dir temporário com espaço e acento no caminho e gera uma `CALANGO_VAULT_KEY` descartável, sem tocar no keyring do sistema;
- executa `calango print-token` e confere que o token não está vazio e que o banco foi criado no data dir;
- no Linux e no macOS, confere permissão 0600 no banco e 0700 no data dir; no Windows registra que a verificação não se aplica (ACL herdada do perfil);
- sobe o daemon numa porta livre de loopback e espera `/healthz`;
- confere que o token autentica `GET /v1/agents` e que a chamada sem token recebe 401;
- encerra o processo e confere que ele saiu dentro do prazo e liberou a porta. No Unix envia SIGTERM e exige saída com código 0 (shutdown pelo contexto cancelado). No Windows, `child.kill()` usa TerminateProcess: o teste prova que o processo morre e solta a porta, não que o shutdown é gracioso;
- confere que o token não aparece na saída do daemon.

## Testes isolados (skips com motivo)

| Teste | Condição para rodar | Motivo do skip na CI | Gate de homologação |
|---|---|---|---|
| `internal/vault.TestOSKeyringRoundTrip` | `CALANGO_TEST_OS_KEYRING=1` | Runners não têm sessão de usuário com keyring desbloqueado; no Linux não há Secret Service. Um resultado ali não provaria o comportamento real. | Rodar `CALANGO_TEST_OS_KEYRING=1 go test ./internal/vault -run TestOSKeyring` numa sessão real de cada sistema (Keychain, Credential Manager, Secret Service). |
| `scripts/signature-check.test.mjs` | `CALANGO_SIGNED_ARTIFACT=<caminho>` | A cadeia de assinatura e notarização ainda não existe. | Apontar a variável para o binário ou app assinado: `codesign --verify --strict` no macOS, `Get-AuthenticodeSignature` = `Valid` no Windows. No Linux o teste é pulado: a verificação é por checksum e assinatura destacada. |

### Descendentes do CLI no Windows

O encerramento da árvore de processos no Windows percorre a árvore de
processos por PID pai
(`internal/harness/process_group_windows.go`): o cancelamento mata o CLI
primeiro, para que ele não crie novos filhos, e depois encerra cada processo
abaixo dele, do mais fundo para o mais alto. A limpeza roda dentro do
callback de cancelamento do `os/exec`, porque o `Start` é interno do
IAPro-SDK: um watcher que esperasse `cmd.Process` leria o campo ao mesmo
tempo em que o `os/exec` o escreve, e o detector de corrida da matriz nativa
(`go test -race`) reprovaria o job.

`TestWindowsCancellationKillsDescendants` roda no runner do Windows, usa
`cmd.exe` no lugar do fake Codex e prova que o processo filho morre com o
cancelamento. `TestWindowsDirectChildKillLeavesDescendant` é o controle
negativo: matar apenas o CLI deixa o filho vivo, o que mostra que a
assertão do teste principal não é vazia.

### Codex falso

O fake do Codex é o próprio binário de teste do pacote `internal/harness`:
`fakeCodex` coloca uma cópia dele chamada `codex` (`codex.exe` no Windows)
num diretório isolado, e o `TestMain` reconhece o nome e responde como o
CLI. Por ser Go, os testes do harness, inclusive
`TestCodexCancellationStopsDescendants`, rodam nos três sistemas sem skip.

## Bugs encontrados pela matriz

**Windows: o `api-token` legado nunca era importado (corrigido na #160).** `readToken` recusava o arquivo pelos bits POSIX, que no Windows sempre saem 0666. A checagem passou a valer só fora do Windows, onde o arquivo herda a ACL do perfil do usuário, e os três testes de importação voltaram a rodar nos três sistemas.

Os testes de vault com keyring falso (`internal/vault/keys_test.go`, `bootstrap_test.go`) continuam rodando em todos os sistemas: eles cobrem a lógica de fallback e a recusa sem keyring.

## Como ler os resultados

- **Resumo do job:** cada `Nativo <runner>` escreve no resumo da execução uma tabela com o resultado de cada etapa, a contagem de testes Go (passaram, falharam, pulados), a lista de falhas, cada teste pulado com o motivo e a tabela do smoke do daemon.
- **Artefatos:** `ci-nativa-<runner>` guarda `go-test.json` (saída completa de `go test -json`) e `smoke.md`, por 30 dias.
- **Gate:** o job `ci-nativa-gate` falha se qualquer plataforma obrigatória falhar. O check `ci-nativa-gate` é obrigatório no ruleset de `develop` (`develop-gate`) e de `main` (`frozen-main`), ao lado do `quality-gate`, com `strict_required_status_checks_policy` ligado: um build não é promovido com regressão em qualquer das três plataformas. A configuração foi aplicada pela API do GitHub em 30/11/2026 e verificada pela leitura de volta dos dois rulesets (checks: `quality-gate`, `ci-nativa-gate`).

Para reproduzir localmente: `go test ./... -race -count=1`, `npm run test:main -w apps/desktop` e `node scripts/daemon-smoke.mjs`. O resumo dos testes Go sai com `go test ./... -json > go-test.json; node scripts/go-test-summary.mjs go-test.json`.

## O que falta para homologar

- Assinatura e notarização dos instaladores e do binário (macOS e Windows), com a verificação de `scripts/signature-check.test.mjs` rodando no pipeline de release.
- Keyring real verificado em sessão de usuário de cada sistema (`CALANGO_TEST_OS_KEYRING=1`), incluindo Secret Service bloqueado no Linux.
- Shutdown gracioso do daemon no Windows: hoje o desktop e o smoke encerram com TerminateProcess; não há sinal de console equivalente ao SIGTERM.
- Instalação limpa, atualização e desinstalação do app Electron empacotado em cada sistema; a CI testa só o processo principal compilado, sem abrir janela.
- Arquiteturas: `ubuntu-latest` e `windows-latest` rodam em amd64 e `macos-latest` em arm64. Linux e Windows em arm64 e macOS em amd64 continuam cobertos só pelo build cruzado do workflow `ci`.

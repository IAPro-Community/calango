# Candidato Linux — estado técnico e homologação

Atualização20/12/2026. Branch dos dois clones: `integration/overnight-linux`. Par final publicado: Calango **873e923603473494c07009199fe2a50a7d71e169** e SDK **acdcf596f235a07ddd7224ed416873258a20b5cb**; gate integral, CI e instaladores desta rodada abaixo.


## Atualização 21/12/2026 (terceira leva) — CLI/MCP de controle, Claude Code e novo gate

- **Par:** Calango `f326b044b4e9c348490ab1f77365df7e090789c8` em `integration/overnight-linux`; SDK inalterado `acdcf596f235a07ddd7224ed416873258a20b5cb` (pin `v0.0.0-20261220044606-acdcf596f235`).
- **PRs novos para develop (OPEN, MERGEABLE, 34/34 SUCCESS, promoção humana):** #351 (`feat/219-headless-cli-mcp`, issue #219 fechada) — CLI headless (`agents list`, `conversations list`, `run get|wait|stop`, `ask --wait`) e servidor MCP stdio `mcp-control` read-only por padrão com `send_message`/`stop_run` opt-in; #352 (`feat/110-claude-code-adapter`, issue #110 fechada) — adaptador Claude Code CLI fresh single-shot, home isolado, credenciais por hint local, MCP via config 0600 sem token no argv, kind `claude` em core/providers/OpenAPI/SDKs.
- **Gate integral:** `run.sh all` 14/14 exit 0 em `.overnight/run-XZF3larw/` (sdk-1.23/1.25/1.26, sdk-race, sdk-react, pin, quality, race, harness, e2e, smoke, package, checksums, upgrade), árvore limpa; entrega em `.overnight/entrega/f326b044b4e9c348490ab1f77365df7e090789c8/` com `.deb` `7a6dae87b03dca55a48502d0c40d65daaed07c56dae0cde25849b0f93505f575`, AppImage `a9dc1ff876063d992cba374d5298812fad1f39064ccd1ce1eefd10920d9d9dbc` e SHA256SUMS conferido.
- **Bloqueios documentados nas issues:** #111 (OpenCode exige `VerifyTerminal` do host sem helper/formato no SDK), #112 (SDK sem pacote/parser `agy`), #121 (depende #53), #122 (depende #57), #125 (além do recorte inicial #39/#40/#63; sem canal/assinatura de release). #127 registra Claude entregue e #111/#112 pendentes.
- **E2E desktop:** duas execuções frias `npm run desktop:e2e -- --retries=0` em `0cdcf0f` (código `f326b04`): 33/33 em 5,2 min e 33/33 em 4,8 min, zero retries; logs em `.overnight/entrega/f326b044…/cold-e2e/`.
- **Limites que permanecem:** validação pessoal de Kiver no Pop!_OS/hardware, leitor de tela real, Figma #175, piloto #188, credenciais pagas reais, AppImage nativa, promoção humana dos PRs.

## Decisão corrente

O par final passou gate integral local (`scripts/overnight/run.sh all`, 14/14 estágios exit 0, árvores limpas), CI principal/nativa/scan e as duas repetições frias E2E sem retries. Instaladores próprios deste source estão em `.overnight/entrega/873e923603473494c07009199fe2a50a7d71e169/`. **Promovido por autorização explícita do mantenedor:** PR332 MERGED em develop como `3f914100f54d5cdbc463090be6d29789764f71c4` (squash, árvore idêntica ao candidato) e PR44 do SDK MERGED em main como `931e8709a4ab58abbe26e034318b9cf9f3e9d815`. PR334 (`develop → main`) MERGED como `3680ca0c10a4cc469cc91f5acea38ddd020fb525`, merge commit com pais `7035cb9`+`3f91410` e árvore idêntica à `develop`; CI e ci-nativa pós-merge SUCCESS. A revisão humana obrigatória foi dispensada por **exceção temporária auditada autorizada pelo mantenedor** (janela 22:55:42–22:55:45Z): somente `required_approving_review_count` 1→0 e `require_last_push_approval` true→false; gates, métodos e `bypass_actors` inalterados; payload restaurado e comparado idêntico ao original (recibo em `.overnight/main-exception-334/`). A entrega congelada f4f16e6 continua histórica (schema19/SDKb444); os novos pacotes têm schema20 e SDK acdc.

| Área | Prova observada | Limite / próximo gate |
|---|---|---|
| SDK | Código acdcf59 (Windows Job Object KILL_ON_JOB_CLOSE) e docs81df; vet/test Go1.23/1.25, vet/race1.26, CI Linux/macOS/Windows SUCCESS | PR44 OPEN; sem promoção SDKmain nesta missão |
| Consumo remoto | `v0.0.0-20261220044606-acdcf596f235`, go/pkg/mod, sem replace/workspace, `go mod verify` aprovado | Não é prova de contas reais ou paridade Nexus |
| Tasks e recuperação | Backend, migration20, CAS/tombstone/audit, correlação de runs, steer durável e recovery; smoke real daemon+TS+SDK | Board visual aprovado e autoria garantida de texto livre não incluídos |
| Conversas e Maestro | JSON inválido400 em vez de200 vazio; `{}` Maestro válido; filho real encerrado após SIGTERM e join antes DB.Close; daemon como líder de grupo POSIX encerra descendentes que seguram pipes (f748740) | Não garante SIGKILL, prazo global2s ou autorização de comandos nativos |
| Quality / race Calango | Gate final: quality, race, harness, e2e, smoke, package, checksums, upgrade todos exit 0 | — |
| Licença |14/14 daemon e payload Electron real, zero skip/falha | Chaves legítimas descartáveis; sem custódia/variável/release de produção |
| Isolamento do payload | SIGTERM antes alterava origem normal do daemon; depois mantém o hash idêntico | — |
| Backup / keyring |30checks entre schemas18/19 e **4/4 casos nativos schema20** em Secret Service real privado com daemons extraídos dos debs (anterior29446d2→atual873e923), sem recompilar | Issue63 encerrada por seus critérios; Pop!_OS/hardware pessoal permanece validação de Kiver |
| Electron / Web / pacotes | Gate final: E2E32/32 sem retries; duas frias32/32 em4,7min e4,8min; deb+AppImage payload idêntico ao linux-unpacked | AppImage nativa não homologada neste host; `.deb` é o caminho recomendado |

Revisões independentes: SDK/lifecycle, Tasks/JSON e configuração/payload isolado APPROVE. O líder mantém análise de PRs, integração e decisão final. Não é revisão humana/jurídica fictícia. Dois subagentes nativos foram utilizados; não se afirma modelo que a ferramenta recusou selecionar.

Revisão independente adicional do delta final (`f4f16e6..873e923` + SDK `acdcf59`), duas lanes read-only (backend Go/SDK e superfície desktop/pacotes/docs): acharam **um defeito alto** e um residual. O alto: `Daemon.stop` havia perdido a escalada para SIGKILL (o timer de 5 s chamava só SIGTERM), podendo pendurar o "Sair" com daemon wedged — corrigido em `e4dd912` (`signalGroup(child, signal)` com SIGKILL no timeout, health-timeout de grupo, `EPERM` não fatal, listener de `exit` removido). O residual (líder morre no SIGTERM e descendente que ignora sobrevive segurando o stdio) foi corrigido em `6ad7414`: o sweep pós-exit sinaliza o grupo pelo pid do líder sem a guarda de reaped. Regressões reais: `daemon-stdio-holder-ignore-term` (líder e filho ignoram SIGTERM → SIGKILL em ~5 s) e `daemon-stdio-holder-child-ignores-term` (líder sai, filho ignorando é varrido); provas negativas falham/travam sem cada correção. Os revisores reajustaram e aprovaram o fix (APPROVE). Também documentado que os pacotes são builds de dev sem chave de licença embutida. Nenhum bloqueador de integridade de pacote/checksum/licença legal/CI.

## Fontes e integração

- Calango:57d2cd5 (Tasks/JSON/lifecycle), 8c54b37 (licença/gate Windows), 5a3c174 (checkpoint documental), f748740 (daemon líder de grupo POSIX encerra descendentes), 84a3a68 (fixture resolve node pelo PATH), e4dd912 (escalada SIGKILL), 6ad7414 (sweep do grupo pós-exit), 9578ac4 (guard de chave no empacotamento), 5a13a8f (chave descartável na CI) e 873e923 (stop termina no deadline; achado da 3ª rodada OpenCode). Checkpoint documental e validação integral têm identidades próprias, sem reetiquetar os pacotes antigos.
- SDK de código consumido: `acdcf596f235a07ddd7224ed416873258a20b5cb` (Windows Job Object KILL_ON_JOB_CLOSE); checkpoint documental publicado `81df32bc66e23b2d4b6ad13ff9cbf763743a0ab0`. Atualizar documentação não exige trocar o pin de código.
- SDK Sum `h1:rU8sioj+lFxji4AwTxWta2joqg0EIWS90vfRw8Bs45g=`; GoModSum `h1:SLKQqo08JxcQgDi8pcuQdvy+HJWoJ5AI/Cgp6khgutg=`.
- PR310: port dos commits31535c56/29322d41 de Kyoto e ampliação do [comentário7879367696](https://github.com/IAPro-Community/calango/pull/310#issuecomment-7879367696), seguida pela correção de isolamento/merge. Branch original preservada. PR283headfadec8: integridade legal no pacote Windows instalado/reinstalado, CI nova ainda não reivindicada.
- CI do par final 873e923: [ci50673863592](https://github.com/IAPro-Community/calango/actions/runs/50673863592), [ci-nativa50673863604](https://github.com/IAPro-Community/calango/actions/runs/50673863604) e [scan50673859885](https://github.com/IAPro-Community/calango/actions/runs/50673859885), todos SUCCESS. CI SDK acdc: push50582437857/PR50582434992/scan50582435068 SUCCESS; Windows/macOS vet/test executados, race Windows skipped por condição preexistente.

## Evidências locais

Raiz `/home/desenvolvedor/calango-night/.overnight/`:

- `run-FK2m69mk/`: gate integral final do par 873e923/acdcf59, 14/14 estágios exit 0 (sdk-1.23/1.25/1.26, sdk-race, sdk-react, pin, quality, race, harness, e2e, smoke, package, checksums, upgrade), dirty vazio, heads==end; duração1060.35s. Logs e SHA256SUMS copiados para a entrega.
- `cold-final-tV1jsLr5/`: duas repetições frias `desktop:e2e -- --retries=0` sobre 873e923/acdc, 32/32 em4,7min e4,8min, zero skips/retries.
- `native-packaged-schema20-g7idi5q3/`: 4/4 casos nativos schema20 (seed com daemon do deb 29446d27, recusa sem keyring, restore e rollback com daemon do deb final 873e923) em Secret Service real privado, UID/PID verificados, backups imutáveis, sem segredo em claro.
- `entrega/873e923603473494c07009199fe2a50a7d71e169/`: deb, AppImage, SHA256SUMS, `run-final/`, `cold-final/`, `schema20-native/` e inventário final (`calango-issues-open.json` 94 issues/8 PRs, `IAPro-SDK-issues-open.json` 13 issues/4 PRs).
- `ralph-sdk36-95an6bil/ci-nativa-{ubuntu,macos}-failed.log`: falha anterior do fixture `CALANGO_TEST_NODE`, corrigida em 84a3a68 e confirmada verde na CI.
- `ralph-sdk-capacity-epj3bac0/`, `ralph-sdk-nonturn-yxhudd6f/`, `ralph-tasks-vd7kkzza/`: provas dos lotes anteriores (SDK, Tasks, smoke24checks, shutdown Maestro).
- `ralph-sdk36-95an6bil/calango-quality-consolidated-after.log`: quality completo antes do último ajuste do fixture.
- `ralph-sdk36-95an6bil/calango-license-desktop-flat-config-after.log`:14/14 no payload privado correto.
- `ralph-sdk36-95an6bil/license-interrupt-before.json` e `license-interrupt-after.json`: mesma interrupção, origem normal alterada antes/imutável depois, original restaurado no laboratório.
- `ralph-sdk36-95an6bil/calango-license-docker-result.json`: exit0, Docker local sem auth/publicação.
- `ralph-sdk36-95an6bil/calango-license-docker-umask077-before.log` e `calango-license-docker-umask077-after.log`: reproduzido invalid/unreadable sob o umask privado do executor; somente licenças sintéticas montadas ganham0644, sementes e diretório continuam privados. Ambas as variantes e desenvolvimento passaram depois, exit0; produção não foi alterada.
- `run-eibJoLDd/`: snapshot117itens. Coleta terminou, mas captura da invocação foi interrompida; não é apresentado como executor integral aprovado.

Nexusdd2 e seis outras fontes foram inventariadas por AST Go/TS/JS sem executar ou editar o produto. Inventário completo de arquivos/símbolos não equivale a paridade semântica. Gate SDK36 permanece separado; o pin Nexuse386 inclui Remote ausente do canonical e não pode ser trocado por aparente equivalência.

OpenCode foi tentado duas vezes em perfil privado sem auth: HTTP429, nenhuma opinião obtida. Não houve troca de modelo para contornar quota, assinatura paga ou credencial pessoal.

## Artefatos do candidato final (873e923 / acdcf59)

Diretório `/home/desenvolvedor/calango-night/.overnight/entrega/873e923603473494c07009199fe2a50a7d71e169/`, schema20, SDK acdc:

| Arquivo | SHA256 |
|---|---|
| `Calango-0.1.0-linux-amd64.deb` | `10a5f9ff2bf0ee6f8ebf3e90b0345c26253aeeb45d8e5a270d5df990bbf94c68` |
| `Calango-0.1.0-linux-x86_64.AppImage` | `1c4c62657dd31295da2bf460094b0279b3187ffee06bf6b2b642d384b00a8ee9` |

`SHA256SUMS` verificado com `sha256sum -c`. Payload idêntico nos três formatos: `app.asar` `2028c8b657d28800c5489d36d59c44a4ec195ae27dcce6e58b2cab193f66f86e`, daemon `daae18652e24a397b9b312a3da10ea2e35ff37a6786af263eae3564d3f0a961a` (estampado `vcs.revision=873e923`, `vcs.modified=false`, Go1.26.12). AppRun sem bypass de sandbox.

**Estes instaladores são builds de desenvolvimento (opt-in explícito):**  os alvos `desktop:package:linux|win|mac` passam pelo guard `scripts/require-license-key.mjs` e recusam empacotar sem `CALANGO_LICENSE_PUBLIC_KEY_EMBED` válida, igual à imagem Docker de release; o build de homologação local só passa com `CALANGO_ALLOW_DEV_PACKAGE=1` (o executor noturno o define) e o pacote sai rotulado como não distribuível. A CI `desktop-linux-package`/`desktop-windows-package` passou a exigir `vars.CALANGO_LICENSE_PUBLIC_KEY_EMBED`. Nesse modo o daemon aceita `CALANGO_LICENSE_PUBLIC_KEY` do ambiente, o que permite autoemitir licença Pro — **não usar estes binários como artefato de distribuição paga**; para release, gerar com a chave pública embutida. Verificado no artefato: daemon sobe com `/v1/license` = `{"state":"none","plan":"free"}` sem chave de ambiente.

Roteiro de homologação pessoal: ver seção seguinte e `DEV/BACKUP_RESTORE.md`; para instalar o `.deb`, usar `sudo apt install ./Calango-0.1.0-linux-amd64.deb` na sessão Linux real (sem `--no-sandbox`).

## Últimos artefatos congelados — históricos, não o source desta rodada

Diretório `/home/desenvolvedor/calango-night/.overnight/entrega/f4f16e658f0a1ce09a364e4054cb7651b06d9bfb/`, schema19/SDKb444:

| Arquivo | SHA256 |
|---|---|
| `Calango-0.1.0-linux-amd64.deb` | `136ef9fe69671a26070649b3f9f1c131fbb169fb30b7e07a1974a21cf95f7a21` |
| `Calango-0.1.0-linux-x86_64.AppImage` | `946aba388472edbf130cbadd9ec45252763b460b486944fc6fc040bf505a7b3e` |

Não renomear nem sobrescrever essa entrega como se contivesse Tasks/schema20/SDK5ba. Novos artefatos terão fonte, gate, checksums e diretório próprios.

## Homologação pessoal e limites preservados

O roteiro final será vinculado aos novos artefatos após a geração/verificação; o diretório histórico acima já contém seu roteiro e evidências. Não é preciso instalar ferramentas de desenvolvimento para usar um pacote pronto.

- Antes de atualizar dados importantes, seguir [BACKUP_RESTORE.md](../BACKUP_RESTORE.md). Snapshot SQLite sem a chave correspondente não restaura o cofre. Não executar binário antigo sobre banco migrado sem compatibilidade comprovada; rollback por snapshot em diretório novo.
- O alvo é .deb na sessão Linux real, sem `--no-sandbox`. Neste host, user namespaces são negados e a AppImage segura recusa helper SUID não configurado. Não alterar a proteção para gerar verde. Nenhuma instalação privilegiada foi feita no host.
- Com desktop aberto, gerar pareamento pela interface Dispositivos e abrir `http://127.0.0.1:7317/web/` no Chromium. Não iniciar um segundo daemon sobre o mesmo banco/porta nem colar tokens em ferramentas externas. Revogação deve cortar também a conexão aberta.
- Conferir Agentes, Conversas, Rotinas, Aprovações, Uso, Auditoria, Dispositivos e Configurações, tema/foco/zoom, bandeja e atalhos. Board novo não foi anunciado.
- Conversa/probe/custo real exige conta dedicada e orçamento autorizado. Os testes desta missão usam fixtures próprias, não certificam login/saldo/cobrança. CLI nativa pode agir fora do gateway MCP; aprovação MCP não é sandbox universal.
- Conectores: catálogo somente por clique; cadastro/permissões continuam pela API, sem promessa de OAuth completo. Rotina Web Executar agora pode esperar tick até30s; no desktop não foi inventado botão correspondente.

[STATUS.md](STATUS.md) classifica todos os117itens atuais. Sete fechamentos concorrentes foram respeitados; epics, fases móveis/híbridas, custódia de produção, jurídico, Figma/leitor físico e piloto humano não foram encerrados por fixtures. Não houve release, force push, deploy externo, conta paga ou uso da sessão pessoal. A exceção única main321 já foi consumida/restaurada e não será repetida; SDKmain não será promovida nesta missão.

Checkpoint autoritativo: `/home/desenvolvedor/calango-night/.overnight/checkpoint.md`; estado Ralph em `../.omx/state/pendencias-linux/ralph-progress.json`.

## Atualização 21/12/2026 — idioma, a11y e pacote do head final

- **Head final da branch:** Calango `e73506c3d0463fcc7b927b7ce9beed2139a6beff` (pai de código `039ca3a`), SDK inalterado `acdcf596f235a07ddd7224ed416873258a20b5cb` (pin `v0.0.0-20261220044606-acdcf596f235`, `go mod verify` ok, sem replace/workspace).
- **PRs abertos para develop a partir de develop (3f91410), checks 17/17 verdes cada:** #338 `feat/desktop-language` (e2be0b5) — seletor de idioma em Configurações → Aparência (seguir sistema/pt-BR/en/es), persistido e aplicado antes da primeira pintura; #339 `feat/desktop-a11y-motion-skip` (612ad87) — `prefers-reduced-motion` no desktop, skip link "Ir para o conteúdo" (removido `.sr-only` legado cujo `clip: rect()` deixava a caixa focada sem hit-test) e `aria-busy` nas 8 telas de lista.
- **Verificação no head e73506c:** `run.sh verify` — sdk-1.23/1.25/1.26, sdk-race, sdk-react, pin, quality, harness, e2e todos exit 0; `race` do Calango falhou uma vez em `TestPTYNeedsWriteScope` com `fork/exec /bin/sh: operation not permitted` (ambiente, não race); isolado passa e o race completo repetido (`go test -race -count=1 ./...`) passou 29 pacotes exit 0. `run.sh package` — smoke, package, checksums, upgrade exit 0 (`.overnight/run-PhausFMb/`). E2E web 2/2 após instalar o Chromium 1254 do Playwright via `playwright install` (cache tinha sido limpo; setup.sh prevê o passo).
- **Pacote do head final:** `.overnight/entrega/e73506c3d0463fcc7b927b7ce9beed2139a6beff/` — deb `c672d3997384b054bb4e49c75bc97919ad005389d5914a83be822ba496026b94`, AppImage `7c3f43188ddd1f80f681d6acddbec765e619c7273c24fddddf190e14b989cec2`, `SHA256SUMS` confere, `results.tsv` 4/4.
- **Pendente (não é código):** Orca/leitor de tela real, revisão visual/Figma (#175), piloto #188 (5 pessoas × 7 dias), homologação AppImage nativa e validação pessoal de Kiver; PR340 (#60, outra sessão) falha só em formatação — fora desta branch.

### Roteiro exato de homologação do pacote final (head e73506c)

Instaladores já verificados em `/home/desenvolvedor/calango-night/.overnight/entrega/e73506c3d0463fcc7b927b7ce9beed2139a6beff/`:

```
cd /home/desenvolvedor/calango-night/.overnight/entrega/e73506c3d0463fcc7b927b7ce9beed2139a6beff
sha256sum -c SHA256SUMS
sudo apt install ./Calango-0.1.0-linux-amd64.deb
```

Abrir o Calango pelo menu; conferir que o daemon sobe e a janela fica utilizável. Para abrir pelo terminal com o fonte local (desenvolvimento, `PATH` com Node/Go do laboratório):

```
cd /home/desenvolvedor/calango-night/calango
export PATH="/home/desenvolvedor/calango-night/.overnight/tools/node/bin:/home/desenvolvedor/calango-night/.overnight/tools/1.26/go/bin:$PATH"
export GOWORK=off GOTOOLCHAIN=local
npm run desktop:build && npm run desktop:start
```

Endereço Web confirmado no código e nos testes: `http://127.0.0.1:7317/web/` (o daemon sobe em `127.0.0.1:7317` por padrão; `CALANGO_ADDR` só aceita loopback). Pareamento: com o desktop aberto, **Dispositivos → gerar código**, abrir `http://127.0.0.1:7317/web/` no Chromium e informar o código. Não iniciar segundo daemon no mesmo perfil/porta; parar com o fechamento da janela (o app encerra o daemon próprio) e não colar tokens em ferramentas externas.

Roteiro de 5 minutos: Configurações → Aparência → Idioma → *Português (Brasil)* (troca imediata, permanece após recarregar); tema escuro/solar; Agentes (criar agente e conta sintética); Conversas (enviar mensagem, ver streaming e cancelar); Aprovações (aprovar/negar); Rotinas (criar, pausar, retomar); Uso (De/Até, agrupar); Auditoria, Dispositivos, Skills; Terminal e Navegador; zoom 200% e foco por Tab. Com fixtures falsas o provider simulado responde; conta real exige credencial dedicada e autorização (não feita nesta missão).

- **Verify final limpo (21/12, head 4e71d70 docs / código e73506c):** `scripts/overnight/run.sh verify` em `.overnight/.overnight/run-1mr5zS8m/` — 10/10 estágios exit 0 (sdk-1.23, sdk-1.25, sdk-1.26, sdk-race, sdk-react, pin, quality, race, harness, e2e), árvores limpas. Cópia em `.overnight/entrega/e73506c3d0463fcc7b927b7ce9beed2139a6beff/run-verify-clean/`.

- **Duas repetições frias E2E no head final (21/12, `npm run desktop:e2e -- --retries=0`):** 32/32 em 5.0 min e 32/32 em 5.1 min, zero retries/skips; logs em `.overnight/entrega/e73506c3d0463fcc7b927b7ce9beed2139a6beff/cold-e2e/`.

## Ciclo de fechamento issue por issue — 21/12 (continuação)

- **#61 — implementada (PR #343 `feat/61-audit-event-matrix`)**: eventos de auditoria para agente (criar/alterar/remover), conta de provedor, memória, rotina e rotação de token; `AppendAudit` na `api.AuditLedger`; matriz completa em `DEV/AUDITORIA_EVENTOS.md`; testes `TestAdminActionsAppendAuditEvents` e `TestAdminAuditDoesNotLeakSecrets`. `go test ./...` verde.
- **#46 — recorte de exportação (PR #344 `feat/46-privacy-export`)**: `GET /v1/privacy/export` JSON versionado com manifesto e contagens; sem digest de token, sem envelope do cofre, sem valor de segredo; `no-store` + attachment; pacote `internal/privacy` com testes unitários e de API. Exclusão/retenção seguem pendentes de aprovação do PO.
- Ambos abertos para `develop`; nenhum merge feito sem revisão verde.

## Retomada 21/12 (pós-e73506c)

- PRs abertos para develop por esta retomada, todos MERGEABLE e 34/34 checks SUCCESS: #342 (#341 idioma do sistema), #343 (#61 matriz de auditoria), #344 (#46/#47 export + descoberta de primeiro uso), #345 (#54 recuperação de aprovação pendente). Promoção é humana (GOAL proíbe integrar PR).
- A discovery (`GET /v1/discovery`) foi portada para a branch do candidato `integration/overnight-linux` (commit 175fe11), com o teste de não-exposição; o teste de #54 já estava na branch. O candidato `e73506c` entregue anteriormente não incluía a discovery; o novo head da overnight a inclui.

### Pacotes do head f690b4e5 (com discovery)

- `run.sh verify` `.overnight/run-Zy42yrHA/` 10/10 exit 0; `run.sh package` `.overnight/run-jksj1SsN/` 4/4 exit 0 (smoke, package, checksums, upgrade).
- Instaladores em `.overnight/entrega/f690b4e56ac8d1a1800f9b017e4bcb6a34a6cd86/`: deb `df904968e5e3681e4b214ab9fdb2233871d8d2274d00a861744f99fd9ac89188`, AppImage `5c761ea2055c13fedfb67217e3b9e3478a7460793d698b9d24ca9948eb4deded`; `sha256sum -c SHA256SUMS` OK.

### Retomada 21/12 (segunda leva)

- Fechadas com evidência: #341 (idioma do sistema; 4209015) e #61 (matriz de auditoria corrigida; 0148888).
- Novos PRs para develop (empilhados para evitar colisão de migrations): #347 (#124 skills propostas), #348 (#218 templates portáveis), #349 (#220 organização de conversas); todos portados à branch do candidato em 3613a76, db6867d, e986619 e 82bc262 (fix gerador Dart).
- `run.sh verify` no head com as novas features: `.overnight/run-D0DJBula/` 10/10 exit 0. Instaladores do head anterior (f690b4e5) permanecem; novo `run.sh package` necessário para o head atual.

### Retomada 21/12 (terceira leva)

- PR #350 (#123): rascunho estruturado de agente a partir de descrição (determinístico, sem concessão de permissões) e criação idempotente por Idempotency-Key (migration 0023); portado à overnight em 1e5ec08.

### Gate integral do head c708156 (com #124, #218, #220, #123)

- `run.sh all` `.overnight/run-3W5ztAzw/`: 14/14 exit 0 (inventory 103 itens, SDK 1.23/1.25/1.26/race/react, pin, quality, race, harness, e2e, smoke, package, checksums, upgrade). Árvores limpas.
- Instaladores em `.overnight/entrega/c70815645cf308042aab33f4e11ab193aa3f2e0d/`: deb `0908d971bc6d5552ce35c3b0eff9cea9eefdbaa0baac67ca3dbfa570ee64c285`, AppImage `e8213753fe7243059fcd962619e07ded65d74c988287a6fbb82b2bd2bb9709a0`; `sha256sum -c SHA256SUMS` OK. SDK inalterado `acdcf596f235a07ddd7224ed416873258a20b5cb`.

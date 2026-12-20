# Candidato Linux — estado técnico e homologação

Atualização20/12/2026. Branch dos dois clones: `integration/overnight-linux`. Esta rodada Ralph ainda está em execução; não confundir evidência anterior com pacote do source atual.

## Decisão corrente

O código novo passou as provas descritas abaixo e as revisões técnicas delimitadas. Lotes congelados em57d2cd5 e `8c54b37a287de45c8d60cc69c54cf94d14e7597f`; falta concluir publicação, gate integral sobre par limpo, E2Es e instaladores próprios para o aceite final. A última entrega congelada f4f16e6 continua histórica e não contém automaticamente Tasks/schema20/SDK5ba.

| Área | Prova observada | Limite / próximo gate |
|---|---|---|
| SDK | Código5ba publicado; vet/test Go1.23/1.25, vet/race1.26, CI Linux/macOS/Windows SUCCESS | Novo head81df32b é somente documentação; pin permanece no código5ba. Não promove SDKmain |
| Consumo remoto | `v0.0.0-20261220025351-5ba01c737781`, go/pkg/mod, sem replace/workspace, mod verify aprovado | Não é prova de contas reais ou paridade Nexus |
| Tasks e recuperação | Backend, migration20, CAS/tombstone/audit, correlação de runs, steer durável e recovery; smoke real daemon+TS+SDK24checks | Backend não é Board visual aprovado nem autoria garantida de texto livre |
| Conversas e Maestro | JSON inválido400 em vez de200 vazio; `{}` Maestro válido; filho real encerrado após SIGTERM e join antes DB.Close | Não garante SIGKILL, prazo global2s ou autorização de comandos nativos |
| Quality / race Calango | Quality completo e race30pacotes passaram; contratos11, main46, renderer78, Web64, UI47 | Quality anterior ao último ajuste exclusivo do fixture; gate final limpo ainda obrigatório |
| Licença |14/14 daemon e payload Electron real, zero skip/falha após correção final; Docker minimal/maestro/development0 | Chaves legítimas descartáveis; não configurada custódia/variável/release de produção |
| Isolamento do payload | SIGTERM antes alterava origem normal do daemon; depois mantém o hash idêntico. YAML real completo com array Linux substituído | Falha intermediária13/14 por concatenação de recursos preservada; assertions não enfraquecidas |
| Backup / keyring |30checks entre schemas18/19 e8casos nativos em Secret Service real privado, incluindo daemons extraídos dos pacotes | Issue63 encerrada por seus critérios; não certifica schema20 sem nova prova nem sessão pessoal Pop!_OS |
| Electron / Web / pacotes | Entrega f4f16e6 tem E2E32, Debian/Ubuntu e evidências próprias | E2Es/pacotes do source novo não foram presumidos |

Revisões independentes: SDK/lifecycle, Tasks/JSON e configuração/payload isolado APPROVE. O líder mantém análise de PRs, integração e decisão final. Não é revisão humana/jurídica fictícia. Dois subagentes nativos foram utilizados; não se afirma modelo que a ferramenta recusou selecionar.

## Fontes e integração

- Calango:57d2cd5 (Tasks/JSON/lifecycle) e `8c54b37a287de45c8d60cc69c54cf94d14e7597f` (licença/gate Windows, autoria dos PRs preservada). Checkpoint documental e validação integral têm identidades próprias, sem reetiquetar os pacotes antigos.
- SDK de código consumido: `5ba01c737781893c62fb7bad732a84ef9c2211e5`; checkpoint documental publicado `81df32bc66e23b2d4b6ad13ff9cbf763743a0ab0`. Atualizar documentação não exige trocar o pin de código.
- SDK Sum `h1:g1AxdpPJW3ytbXql0fDKdlDBSBTIwEkhJFMtNamFdxY=`; GoModSum `h1:SLKQqo08JxcQgDi8pcuQdvy+HJWoJ5AI/Cgp6khgutg=`.
- PR310: port dos commits31535c56/29322d41 de Kyoto e ampliação do [comentário7879367696](https://github.com/IAPro-Community/calango/pull/310#issuecomment-7879367696), seguida pela correção de isolamento/merge. Branch original preservada. PR283headfadec8: integridade legal no pacote Windows instalado/reinstalado, CI nova ainda não reivindicada.
- CI exata do SDK5ba: [push50572718039](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572718039), [PR50572720792](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572720792), [scan50572717986](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572717986). Windows/macOS vet/test executados; race Windows skipped por condição preexistente.

## Evidências locais

Raiz `/home/desenvolvedor/calango-night/.overnight/`:

- `ralph-sdk-capacity-epj3bac0/`: controle antes/depois do limite de discovery e matriz SDK.
- `ralph-sdk-nonturn-yxhudd6f/`: filhos reais non-turn, fixture Windows corrigida, CI e pin remoto.
- `ralph-tasks-vd7kkzza/`: Tasks/steer/cookie/JSON, HTTP/MCP e smoke24checks, shutdown Maestro. O raw de uma rodada intermediária expirou; recibo observado é identificado como tal, não recriado como raw.
- `ralph-sdk36-95an6bil/calango-quality-consolidated-after.log`: quality completo antes do último ajuste do fixture.
- `ralph-sdk36-95an6bil/calango-license-desktop-flat-config-after.log`:14/14 no payload privado correto.
- `ralph-sdk36-95an6bil/license-interrupt-before.json` e `license-interrupt-after.json`: mesma interrupção, origem normal alterada antes/imutável depois, original restaurado no laboratório.
- `ralph-sdk36-95an6bil/calango-license-docker-result.json`: exit0, Docker local sem auth/publicação.
- `ralph-sdk36-95an6bil/calango-license-docker-umask077-before.log` e `calango-license-docker-umask077-after.log`: reproduzido invalid/unreadable sob o umask privado do executor; somente licenças sintéticas montadas ganham0644, sementes e diretório continuam privados. Ambas as variantes e desenvolvimento passaram depois, exit0; produção não foi alterada.
- `run-eibJoLDd/`: snapshot117itens. Coleta terminou, mas captura da invocação foi interrompida; não é apresentado como executor integral aprovado.

Nexusdd2 e seis outras fontes foram inventariadas por AST Go/TS/JS sem executar ou editar o produto. Inventário completo de arquivos/símbolos não equivale a paridade semântica. Gate SDK36 permanece separado; o pin Nexuse386 inclui Remote ausente do canonical e não pode ser trocado por aparente equivalência.

OpenCode foi tentado duas vezes em perfil privado sem auth: HTTP429, nenhuma opinião obtida. Não houve troca de modelo para contornar quota, assinatura paga ou credencial pessoal.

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

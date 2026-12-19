# Candidato Linux — resultado técnico e homologação

Data: 18/12/2026. Branch dos dois projetos: `integration/overnight-linux`.

## Decisão de entrega

O conjunto abaixo foi integrado, publicado e exercitado em Linux. É um **candidato interno com bloqueio específico da AppImage neste host**, não uma release, aceite da V1 inteira ou homologação de providers reais. O sandbox não foi desativado para transformar esse bloqueio em verde.

| Área | Resultado | Limite da evidência |
|---|---|---|
| IAPro-SDK e consumidor Calango | Matriz Go, race, React, CI do SDK e resolução externa do pin passaram | Não certifica paridade com Nexus nem conformance de contas reais |
| Núcleo, persistência, recuperação e segurança Web | Testes, race e smoke passaram | Chaves, contas, conectores e efeitos de teste controlados; não foram usadas credenciais reais |
| Electron e Chromium | Gate E2E31/31 e duas execuções frias adicionais31/31, sem retries; navegação Web real em Chromium gerenciado | Xvfb/ambiente controlado não substituem bandeja, keyring, GPU e leitor de tela na sessão pessoal |
| Pacote .deb amd64 | Instalação, atualização, reinstalação de duas builds reais, reinício, preservação do cofre e remoção passaram em Debian12/Ubuntu24.04 | Smoke gráfico do script de contêiner usa bypass de sandbox preexistente; **não prova sandbox nativo** |
| AppImage x86_64 | Compilada, checksum, conteúdo legal, daemon e launcher efetivo verificados | **Abertura segura bloqueada neste host**: namespaces negados e helper SUID sem configuração adequada |
| Design e acessibilidade | Kit, contraste de foco, axe, teclado,11 telas, zoom200% e forced-colors emulado exercitados | Sem aceite Figma, leitor de tela físico ou aceite humano do piloto |

### Bloqueio da AppImage, sem contorno inseguro

`unshare -Ur true` falhou com `uid_map: Operation not permitted`. A AppImage final, extraída e aberta sem flags de bypass, recusou o helper de sandbox não configurado como root/4755 e terminou com exit133. O launcher herdado acrescentava automaticamente `--no-sandbox` nessa condição; o comportamento foi reproduzido e removido em `2257fe9`.

O launcher rastreado agora preserva argumentos e código de saída, sem relaxar a proteção. A entrada desktop final é `Exec=AppRun %U`. Não alterar permissões do host, política de namespaces ou flags para esconder essa falha. O .deb instalado normalmente é o primeiro caminho de homologação; seu sandbox na sessão gráfica pessoal ainda precisa ser observado. Nenhuma instalação privilegiada foi feita no host pessoal.

## Fontes congeladas

| Componente | Identidade verificada |
|---|---|
| Calango: árvore limpa do gate e origem dos artefatos | `29446d27e419cba2e7ece9d4142e8d099077e9bf` |
| SDK: head publicado e testado, última alteração somente documental | `d5fa43732bb334ccc68e734c75143705035da388` |
| SDK: código consumido pelo Calango | `b4440015577fcc47f12d74fbe39b391f507d6a71` |
| Pin Go externo | `v0.0.0-20261218220022-b4440015577f` |

A resolução do módulo remoto e `go mod verify` passaram, sem `replace` ou workspace publicado. O commit de fechamento posterior no Calango modifica somente documentação; não redefine a identidade dos binários acima. Os códigos permanecem nas branches de trabalho; main/develop, releases e tags não foram alterados.

CI do SDK aprovado no head indicado: <https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50399762786>. O workflow do Calango filtra pushes main/develop ou PR; o push da branch de integração não disparou um gate remoto equivalente. O executor local integral é a evidência desta entrega, não um CI inventado.

### Integração e correções relevantes

- Alterações recentes já integradas foram examinadas antes dos ports. #315 foi incorporado preservando autoria; não se reaplicou uma implementação paralela de Provider Manager.
- Calango #269/#270: TLS com CA verificada e isolamento entre instâncias; revogação de WebSocket aberto sem renovar a sessão por idle. A reconciliação preservou a fronteira do proprietário.
- Calango #313 substitui a stack antiga #262: journal durável antes do dispatch; tentativas de efeito incerto não são reenviadas automaticamente após restart. #306 cobre falha agendada, recuperação e próxima ocorrência.
- Calango #282/#308/#309: foco compartilhado, aviso do home estável Maestro nos três idiomas e acessibilidade das11 telas. #307 atualiza guias; #277 incorpora apenas o opt-in Web/TLS compatível, sem deployment externo.
- Calango #294: script de reinstalação de builds distintas integrado sem workflow experimental. A prova final usou dois .deb reais0.1.0, sem fabricar uma versão anterior para esse ensaio.
- Calango #319: catálogo MCP consultado só por clique. Reproduzidos nome inválido do conector e incompatibilidade de descoberta; fixture corrigida em `71aa6c0` para slug e resposta protocolar -32601 em `server/discover`, permitindo fallback `initialize`. `tools/call` continua recusado. Head remoto final `06bc35c` foi revisado: ajuste equivalente, mais auditoria de discover; não se duplicou o patch.
- SDK #41: aliases argv atômicos e argumentos literais após `--`. #32: catálogo vinculado à fonte e identidade integral da conta. #33: runtime OpenCode JSONL experimental conservador, sem habilitá-lo no host. A alteração `b444001` evita construir mapa a cada evento.
- SDK: teste de permissão da lease tornou a condição0755 explícita, independente de umask077; a validação de produção não foi enfraquecida.
- Executor: o `env` pessoal no PATH não executava seus argumentos e produzia falsos verdes. Wrappers agora usam `command -p env` ou `/usr/bin/env`, sem alterar o helper pessoal. Falhas de inotify/GPU foram investigadas; somente o snapshot E2E dispensa watchers de hot reload. Timeouts/retries, CSP e sandbox não foram relaxados para aprovar a suíte.

## Evidências executadas

Raiz privada dos logs: `/home/desenvolvedor/calango-night/.overnight/`. Eles não foram publicados, pois podem conter perfis e detalhes do laboratório. O inventário público é [STATUS.md](STATUS.md).

### Gate final limpo

`run-8bYwyHUk/`: `bash scripts/overnight/run.sh all`, **exit0**, ambos os repositórios limpos e heads inalterados. Todos os14 estágios retornaram0:

| Verificação | Resultado observado |
|---|---|
| SDK vet/test completos | Go1.23.12,1.25.14 e1.26.12 aprovados |
| SDK race e React | Race1.26 aprovado; React4/4, typecheck e pack dry-run aprovados |
| Pin do consumidor | Download externo/checksums/mod verify aprovados |
| Quality Calango | Formato, lint, contratos, licenças e builds aprovados |
| Testes frontend | Contratos11/11; main46/46; renderer78/78; Web64/64; UI47/47 |
| Race Calango | Aprovado |
| Electron + Web E2E |31/31, sem retries |
| Smoke do daemon |15/15 |
| Pacotes e checksums | .deb e AppImage Linux x64 gerados e verificados |
| Instalação/upgrade/remoção | Debian12 e Ubuntu24.04 aprovados |

Contagem adicional por `go test -json -count=1 ./...` no Go1.26, em `go-counts-3xdvHtAi/`: SDK373 testes/subtestes aprovados, zero skip/falha,30 pacotes; Calango709 aprovados,3 skips, zero falha,29 pacotes. São contagens de uma execução, não a soma repetida da matriz. Skips explícitos: helper process do Maestro e dois ensaios de keyring nativo que exigem autorização/sessão interativa. Não foi ativado o chaveiro pessoal.

### Provas complementares

- `cold-release-ynrRZuBb/`: duas execuções nativas independentes31/31 sobre o par final, zero retries. Cópia em `entrega/<sha>/e2e-cold/`.
- `entrega/<sha>/reinstall-distinct.log`: final contra `intermediario-e8a4773`, com `--same-version-distinct-builds`; Debian12 e Ubuntu24.04 passaram. Arquivos, licenças integrais, dependências, daemon instalado, segredo/metadados do cofre e token após restart, app instalado e purge foram exercitados. O limite de sandbox do contêiner está declarado acima.
- Restore/rewrap/snapshot/migration passaram com race nos testes existentes, incluindo chave incorreta. Não foi duplicado o teste já presente em `internal/store/vault_backup_restore_test.go`. Não se afirma restore manual entre versões distintas de esquema ou keyring real.
- Chromium gerenciado, sem usar navegador pessoal: pareamento real do perfil sintético, pt-BR, Hoje/Conversas/Aprovações, larguras320/390/768/1440, dark/solar, sem overflow ou erros de navegador. Evidências visuais também em `e2e-container-evidence/e2e-results/`. Sessões e daemons manuais foram encerrados.
- `entrega/<sha>/web-packaged.json`: daemon extraído do pacote final em perfil novo; `/healthz`200, `/web/`200 e `/v1/agents` sem token401 em `127.0.0.1:7317`. Serviço encerrado para liberar a porta.
- `performance-linux.json`:30 amostras do daemon; cold start49ms, pico RSS29464KiB, primeiro texto sintético28.17ms, reconexão3.847ms. Não é benchmark de Electron ou provider real.
- `entrega/<sha>/electron-performance.json`: três perfis novos Electron/daemon em Xvfb, prontidão conjunta de tela e API1540/1320/1480ms; RSS somado da árvore812480/805428/801432KiB. Soma inclui páginas compartilhadas mais de uma vez, **não PSS**. Ambiente Linux x64/KVM, Xeon Gold5318Y2.10GHz,16 CPUs lógicas, Node22.24.0, Electron45.4.1. Não é medição da GPU/sessão pessoal nem de execução de modelo. O teste temporário foi removido.

Falhas anteriores não são aceite: primeiro E2E e primeiras invocações da matriz afetados por `env` eram falsos verdes; falhas posteriores de inotify/GPU estão nos logs históricos. `run-gutSAZhc` terminou1 por mudança documental durante a execução, apesar de14 estágios0. A primeira instrumentação de performance consultou o daemon antes do boot em uma amostra; foi corrigida para aguardar prontidão de GET somente no teste descartável, sem alterar o produto (`electron-performance-initial-failure.log`). A prova final limpa não reutiliza nenhum desses resultados como sucesso.

## Artefatos para homologação

Diretório absoluto:

`/home/desenvolvedor/calango-night/.overnight/entrega/29446d27e419cba2e7ece9d4142e8d099077e9bf/`

| Arquivo | SHA256 |
|---|---|
| `Calango-0.1.0-linux-amd64.deb` | `9d9a36400df1c86aeba4034c626e59dea5d02af7acd3d08782ad0faa6cd0372c` |
| `Calango-0.1.0-linux-x86_64.AppImage` | `6c2e0c39e2be8f747601e03450bdaf323e475750a053a6464e4af53bb4e1d370` |

`SHA256SUMS`, heads, resultados do executor, smoke, métricas e provas adicionais acompanham a entrega local. O .deb identifica `calango-desktop`, versão0.1.0, arquiteturaamd64. Não há release publicada nem atualização automática assinada configurada.

## Roteiro pessoal de homologação Linux

Você não precisa recompilar nem repetir os testes de desenvolvimento. Instalação privilegiada e sessão gráfica pessoal ficam para sua validação; esta execução não pediu sudo nem ocupou seu display.

### 1. Conferir e instalar o candidato

Feche uma instância anterior do Calango antes de trocar o pacote. Não use perfil E2E como perfil pessoal nem mantenha dois daemons sobre o mesmo banco/porta.

```bash
cd /home/desenvolvedor/calango-night/.overnight/entrega/29446d27e419cba2e7ece9d4142e8d099077e9bf
sha256sum -c SHA256SUMS
sudo apt install --reinstall ./Calango-0.1.0-linux-amd64.deb
calango-desktop
```

Os dois checksums devem retornar `OK`. O aplicativo deve abrir e iniciar seu daemon embutido. Se houver falha de keyring, desbloqueie o cofre da sessão; não use segredo em texto puro como correção. Se houver falha de sandbox, registre-a como bloqueio, sem `--no-sandbox`. A AppImage está entregue para inspeção, mas sua abertura segura neste host permanece bloqueada conforme descrito acima.

### 2. Conferência visual e persistência, sem gastar

1. Percorra Agentes, Conversas, Rotinas, Aprovações, Uso e custos, Auditoria, Dispositivos e Configurações. Confira dark/solar, navegação por Tab, foco visível e zoom200%.
2. Em Agentes, confira **Conectar um modelo** e os estados de CLI/conta ausentes. Não forneci credenciais reais nem habilitei OpenCode experimental. Um CLI ausente deve produzir orientação, não um processo falso.
3. Confira a criação/edição de agente com conta de teste autorizada, política **Sempre perguntar**, e a persistência após fechar/reabrir. Não habilite ações externas ou reutilize uma conta pessoal por acidente.
4. Confira bandeja e atalhos na sua sessão. Se optar por testar **Iniciar com o sistema**, volte ao estado inicial após a conferência. Esta parte não foi declarada aprovada por Xvfb.

### 3. Web no mesmo nó

1. Com o desktop aberto, entre em Dispositivos e gere um código de pareamento de uso único para seu navegador, com o escopo desejado.
2. Abra `http://127.0.0.1:7317/web/` no Chromium e pareie com esse código. Não cole token do daemon, cookie ou chave de provedor em ferramentas externas. Não é necessário iniciar um segundo daemon ou um servidor Vite.
3. Confira Hoje, Conversas e Aprovações; estreite a janela e altere o tema. Atualize a página e confira o histórico existente.
4. Revogue o dispositivo pelo desktop: a sessão Web deve perder acesso, inclusive conexão aberta. Novo acesso exige novo código. Restart do nó também invalida a sessão Web.

### 4. Conversa, rotinas e aprovações com autorização de uso

Estas etapas podem invocar um modelo. Execute somente após escolher uma conta de teste e autorizar seu próprio orçamento; **nenhuma conta/chave paga foi usada nesta missão**. O verde automatizado desses fluxos usa providers sintéticos, não comprova login, saldo ou cobrança reais.

- Envie uma solicitação sem dados sensíveis; confira streaming, cancelamento e histórico após reload/reabertura. Não reenvie automaticamente uma ação de efeito incerto.
- Crie uma rotina, confira fuso e agenda, pause/retome. No Web, **Executar agora** entra na fila e pode aguardar até30s. No desktop não há esse botão; não procurar uma ação inexistente.
- Confira custo calculado, estimado e desconhecido separadamente. Desconhecido não significa grátis nem quota disponível.
- Em um conector local de teste previamente autorizado, confira o catálogo por clique e revise aprovar/negar. Cadastro de conectores/permissões ainda é pela API; a tela não promete cadastro/OAuth. Comandos nativos de CLI não passam necessariamente pelo gateway MCP: aprovação MCP não é sandbox universal.

Não é necessário configurar VPS, billing, celular ou Nexus para esta homologação individual. Registre versão, passo, resultado esperado/observado e log sem segredos caso encontre falha.

## Inventário, fronteiras e retomada

[STATUS.md](STATUS.md) classifica individualmente148 entradas: Calango102 issues/26 PRs, SDK14 issues/6 PRs. Snapshot final `run-93pzwmD5` não contém inclusão, remoção ou mudança de head/updated_at em relação ao gate integral. Nenhuma issue foi encerrada ou PR incorporado remotamente na base principal.

Pendências não são funcionalidades disfarçadas:

- Board #207 **não entregue**: falta frame desktop oficial/validação da proposta exigidos pelo contrato de design. Rotinas não foram renomeadas como Board.
- Atualização automática assinada #125, exclusão/retenção #46, OAuth #122, mídia #286, remoto/híbrido, billing e colaboração não foram anunciados como prontos. Dependências e decisões estão na classificação individual.
- SDK Remote Connect #34/#35 não integrado por gate #36/Nexus não autorizado. #37 declara auditoria incompleta; não houve importação de AGENTS nem remoção de componentes do outro consumidor.
- Windows/macOS/mobile, keyring real, providers reais, hardware, Figma, jurídico e piloto humano de cinco pessoas/sete dias permanecem fora da comprovação técnica desta rodada. Nenhum aceite foi inventado.
- Nenhuma release, force push, deploy externo, alteração em main/develop ou uso de recursos pagos foi realizado.

Checkpoint local autoritativo: `/home/desenvolvedor/calango-night/.overnight/checkpoint.md`. Preserva SHAs, decisões, evidências e bloqueio remanescente. Instalador/executor preparados foram utilizados: `scripts/overnight/setup.sh` sem instalação privilegiada e `scripts/overnight/run.sh all`. Artefatos não são recompilados pelo roteiro pessoal.

### Recuperação segura

Antes de atualizar um perfil com dados importantes, siga [BACKUP_RESTORE.md](../BACKUP_RESTORE.md): snapshot consistente do banco mais a chave correspondente, mantidos locais e protegidos. Cópia apenas do SQLite não substitui o segredo do cofre. Preserve o perfil que falhou; faça a restauração em diretório novo e valide antes da troca. Não execute um binário antigo sobre banco já migrado sem compatibilidade comprovada.

Para código, rollback é por reversão explícita dos commits de integração na branch de trabalho, sem reset destrutivo, force push ou movimento de main/develop. A reinstalação da build anterior não é autorização para downgrade de esquema; a prova automatizada aqui preservou dados entre builds0.1.0, não garantiu downgrade arbitrário.

# Histórico de alterações

Alterações relevantes serão registradas por versão publicada.

## Não publicado

### Entrega para homologação (dezembro de 2026)

**Novo**

- Contas Claude Code CLI, sem ferramentas nativas; a execução é encerrada se o CLI anunciar outra ferramenta (#110).
- Skills propostas: só ficam ativas após aprovação da versão que a pessoa leu (#124).
- Modelos portáteis de agentes, rotinas e skills pela API; a importação exige confirmar a prévia exata (#218).
- Conversas com busca, fixar, arquivar e não lidas (#220). O que a Web guardava no navegador é migrado uma vez para o daemon.
- Rascunho de agente a partir de uma descrição, montado localmente (#123).
- Linha de comando para agentes, mensagens e execuções, e servidor MCP de controle, que por padrão só lê (#219).
- Projetos autorizados (só dentro da pasta pessoal ou de `CALANGO_PROJECTS_ROOT`), worktree por tarefa, árvore de arquivos, diff e editor (#82, #83, #85).
- Exportação dos dados do dono, com aviso de texto livre não revisado (#46).
- `deploy/prepare-agent.sh` cria a conta, guarda a chave e cria o primeiro agente num VPS sem Desktop (#72).
- `deploy/backup.sh` copia e restaura os dados de um nó de VPS (#72).
- A imagem `maestro` traz o Codex CLI, sem conta. Com `prepare-agent.sh --provider codex`, um agente no VPS usa conectores e pede aprovação (#72, #188).

**Corrigido**

- Agentes com conta Codex conseguem usar ferramentas que escrevem. O Codex as cancelava antes de o Calango pedir a sua aprovação.
- A imagem `maestro`, padrão no VPS, não tinha certificados raiz, e o Calango não conseguia chamar a API da Anthropic.
- Contas Codex com login por chave de API são reconhecidas. Antes, só o login pelo ChatGPT funcionava.
- Parar uma execução no instante de uma gravação podia travar o banco, e o daemon deixava de gravar por tempo indeterminado. O driver SQLite foi atualizado.

**Compatibilidade e atualização**

- `calango help` mostra os comandos, e um comando desconhecido é recusado. Antes, os dois iniciavam o daemon e atualizavam o banco.
- O banco vai do esquema 0020 ao 0024 na primeira abertura. A volta exige restaurar o backup feito antes: veja [DEV/BACKUP_RESTORE.md](DEV/BACKUP_RESTORE.md).
- Aprovar uma skill exige `version`, e importar um modelo exige o `digest` da prévia.

**Limitações conhecidas**

- Nenhum pacote é assinado e não há atualização automática.
- Contas reais, custo real, TLS público e uso no Pop!_OS ainda dependem de homologação (#53, #60, #188, #285).
- Modelos e skills propostas não têm tela.

### Alterações anteriores

- Empacotar desktop (`desktop:package:linux|win|mac`) agora exige a chave pública de licença embutida (`CALANGO_LICENSE_PUBLIC_KEY_EMBED` válida), com o mesmo guard da imagem Docker de release; sem ela o script recusa antes do build. Build de desenvolvimento/homologação só passa com `CALANGO_ALLOW_DEV_PACKAGE=1` explícito e não deve ser distribuído. A CI de pacote desktop passou a exigir `vars.CALANGO_LICENSE_PUBLIC_KEY_EMBED`.
- Encerrar o aplicativo não pode mais ficar pendurado: o daemon owned roda como líder do próprio grupo POSIX, o grupo inteiro recebe SIGTERM no Stop e, se algum processo ignorar o sinal, SIGKILL após o prazo de 5 s; o mesmo grupo é terminado quando o daemon não responde ao `/healthz` no início. Regressões usam daemon e descendente reais, inclusive um fixture que ignora SIGTERM. Próximo do pin acdcf59 do SDK, que encerra Jobs do Windows quando o dono fecha.

- Backend persistente de tarefas com API/OpenAPI e clientes TS/Dart: criação idempotente, revisão CAS em string decimal, vínculo de execuções ao pipeline existente, histórico e exclusão por tombstone com auditoria atômica. Estado editorial não é inferido do resultado do run; nenhuma UI Board nova foi consolidada sem seu aceite visual.
- Continuação por steer persistida antes do cancelamento, inclusive parada/transição atômica de predecessor enfileirado; restart interrompe descendentes transitivos de execução incerta em vez de reenviá-los. Sessão Web piloto não ganha acesso indireto a tarefas por endpoints de conversa/run.
- Atualizado SDK para pin remoto imutável5ba01c7: capacidade de discovery preservada através de invalidação e lifecycle de subprocessos non-turn compartilhado. Disponibilidade, login de quota e app-server deixam de depender dos helpers locais duplicados.
- Corrigido shutdown normal do scheduler Maestro: o daemon aguarda seu encerramento antes de fechar o banco, e o executor usa o cleanup de árvore do SDK. Regressão e daemon real comprovam o filho encerrado após SIGTERM; não é garantia para SIGKILL ou prazo global de recuperação.
- JSON inválido agora devolve erro400 nos handlers de conversa/Maestro em vez de sucesso200 vazio. Update/rollback Maestro aceitam o objeto JSON vazio válido sem mudar autorização ou efetuar instalação real nos testes.
- Build de licença aceita chave pública opcional validada e a embute no daemon/variantes Docker; release de imagem falha antes da publicação se faltar configuração válida. Port dos commits de Kyoto no PR310, com teste ampliado do comentário7879367696: daemon e payload Electron reais, chaves descartáveis e downgrade para Free sem perda de memória após reinício. Nenhuma chave de produção ou release foi configurada.
- Gate de integridade do pacote Windows instalado/reinstalado usa o verificador existente para comparar os arquivos legais byte a byte, incluindo NOTICE do SDK, em vez de verificar só sua existência (PR283).

- Prova reproduzível de backup offline e rollback com dois binários Linux reais (`npm run backup:restore:test`, #63): migração entre schemas, recuperação do token guardado no cofre, rotação de chave, recusa de chave incorreta e restauração do snapshot pré-atualização, sem usar dados pessoais ou provedores reais.

- Variante `maestro` da imagem do nó (`X.Y.Z-maestro`, Node.js 24 LTS e npm, não root), padrão do instalador (`--variant minimal` para a distroless), para o Orquestrador Maestro se instalar e se atualizar no VPS; teste de ponta a ponta em `deploy/test/maestro-vps-e2e.sh`.
- Instalador de VPS em uma linha (`deploy/install.sh`), Compose com Caddy/TLS automático, chave do cofre como secret e `CALANGO_TRUSTED_PROXIES`, subcomando `calango healthcheck` e publicação da imagem multi-arquitetura (amd64/arm64) no GHCR por tag de release.
- Governança orientada a issues, templates de contribuição e gate de CI (pendente de revisão e confirmação administrativa).
- Política operacional em português brasileiro e registro retroativo do trabalho anterior à governança.

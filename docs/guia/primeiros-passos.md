# Primeiros passos

## Disponível hoje

O Calango ainda não tem versão publicada. Para usar, você compila a partir do código. O app desktop sobe o processo `calango` sozinho e conversa com ele só pela própria máquina (`127.0.0.1:7317`).

### O que você precisa

- Git.
- Node.js 22.12 ou mais novo.
- Go 1.26 ou mais novo (o build compila o processo `calango`).
- Um modelo para conversar, de um destes jeitos:
  - **Codex:** o [Codex CLI](https://github.com/openai/codex) instalado e com login feito (`codex login`);
  - **Claude Code:** o Claude Code CLI instalado e com login feito;
  - **Anthropic:** uma chave da API Anthropic.
- Um cofre do sistema operacional desbloqueado (chaveiro do GNOME/KDE no Linux, Keychain no macOS, Gerenciador de Credenciais no Windows). É lá que fica a chave do cofre do Calango.

### Instalar e abrir

```bash
git clone https://github.com/IAPro-Community/calango.git
cd calango
npm ci
npm run desktop:build
npm run desktop:start
```

`desktop:build` compila o processo `calango` em `bin/calango`, o processo principal do Electron e a interface. `desktop:start` abre o app.

> [!NOTE]
> Executado no Linux. No Windows e no macOS os mesmos comandos devem funcionar, mas não foram executados para este guia. O instalador Windows está em validação interna; quando sair, este passo muda.

Se o app não abrir e o terminal mostrar `OS keyring unavailable`, desbloqueie o cofre do sistema e tente de novo. O Calango não guarda segredos em texto puro; sem cofre, ele não sobe. Num Linux sem chaveiro (servidor, contêiner), defina a chave do cofre por `CALANGO_VAULT_KEY` ou `CALANGO_VAULT_KEY_FILE`, como em [Calango no VPS](vps.md).

> [!NOTE]
> `desktop:build` não compila o cliente Web. Para o daemon servir `/web/` no navegador, rode `npm run web:build` e depois recompile o daemon (`npm run build:daemon -w apps/desktop`). Sem isso, `/web/` mostra só a mensagem "Cliente Web não compilado".

### Conectar um modelo

Na primeira abertura aparece **Configure seu primeiro agente**. Clique em **Conectar um modelo** e escolha o tipo de conta:

- **Codex:** a conta com o rótulo `default` reutiliza o login local do Codex CLI, independentemente da ordem em que foi criada. No terminal do mesmo usuário do sistema que abre o Calango, rode `codex login status` para conferir o login sem enviar mensagem a um modelo. Se não estiver conectado, rode `codex login`. Se o Calango não encontrar o executável ao abrir pelo menu, confira se o Codex está no `PATH` da sessão gráfica, que pode ser diferente do terminal. Depois de ajustar o `PATH`, reabra o Calango. Contas com outro rótulo usam pasta própria e o login precisa ser feito nessa pasta, conforme a instrução exibida no app (`CODEX_HOME=... codex login`).
- **Anthropic:** cole a **Chave da API Anthropic**. Ela vai para o cofre e nunca volta para a tela. O login do Claude Code não substitui a chave nesse tipo de conta; para usá-lo, escolha **Claude Code**.

- **Claude Code:** a conta com o rótulo `default` usa o login local do CLI (`claude auth login`). Contas com outro rótulo usam pasta própria, com `HOME` e `CLAUDE_CONFIG_DIR` definidos na instrução de login exibida no app. O Calango desliga as ferramentas nativas do CLI: o agente só responde texto e usa os conectores que você liberou. Se o CLI anunciar outra ferramenta, a execução é encerrada. Conversas com conta real ainda não foram homologadas (#53).

As contas são gerenciadas na tela **Agentes**.

> [!WARNING]
> No Linux, confira os caminhos antes de copiar as instruções de login de uma conta isolada. Enquanto a instrução exibida não proteger caminhos com espaços ou caracteres especiais (#390), não a execute nesses casos: o shell pode interpretar o caminho como partes de um comando. Use a conta de rótulo `default` enquanto isso, se quiser reaproveitar o login local. Os exemplos de login isolado usam sintaxe de shell POSIX; ainda não há homologação de conta real em Windows ou macOS.

### Criar o primeiro agente e conversar

1. Em **Agentes**, crie um agente, escolha a conta e defina **Quando pedir aprovação**:
   - **Sempre perguntar**;
   - **Só ações sensíveis** (padrão);
   - **Confiar nas ações comuns**.
2. Em **Conversas**, abra uma conversa com o agente e mande a primeira mensagem. Você pode parar uma resposta no meio.
3. Quando uma ferramenta de escrita exposta pelo gateway MCP exigir autorização, a execução fica em **Aguardando sua aprovação** e o pedido aparece em **Aprovações**. Comandos nativos do CLI não passam necessariamente por esse gateway: não considere essa proteção uma garantia de aprovação de toda ação externa. Use somente ambientes e ferramentas autorizados; veja [ADR 0021](../../DEV/ADR/0021-fronteira-execucao-harness.md).

Em **Agentes**, você também pode descrever o agente em texto e clicar em **Gerar rascunho**. O rascunho é montado neste computador, sem chamar um modelo, e só preenche o formulário: revise e salve. Ferramentas e permissões nunca saem da descrição. Se o rascunho não sugerir um limite de tokens válido, o formulário mantém o valor que já estava nele (inicialmente 1.000.000 tokens por mês). Confira esse valor antes de criar o agente.

Em **Conversas**, busque por título ou agente, fixe e arquive. Arquivar não cancela a execução nem apaga o histórico.

### Outras telas

- **Projetos:** autorize a pasta de um repositório Git e crie um worktree por tarefa. A pasta precisa estar dentro da sua pasta pessoal; para usar outro disco, inicie o Calango com `CALANGO_PROJECTS_ROOT` apontando para ele. Dá para ver as alterações, editar arquivos, abrir no terminal, integrar na branch padrão ou descartar. O Calango recusa integrar ou descartar quando há trabalho não salvo em commit ou quando o repositório mudou no meio da operação. Salvar no editor grava no disco; o commit é seu.

- **Rotinas:** pedidos que o agente roda sozinho, por agenda cron (por exemplo `0 8 * * 1-5`) ou por intervalo (`1h`). Na tela do app dá para criar, pausar e retomar. Rodar uma vez na hora não tem botão no desktop: use `POST /v1/routines/{id}/run` ou o botão **Executar agora** do [Piloto Web](piloto-web.md). A execução entra na fila e começa no próximo ciclo do agendador, em até 30 segundos.
- **Uso e custos:** tokens e custo agrupados por agente, rotina ou modelo. Quando o preço do modelo não é conhecido, a linha aparece como custo desconhecido.
- **Auditoria:** verifica a cadeia de registros (cada entrada depende da anterior) e exporta em JSONL ou CSV.
- **Configurações:** contas, cofre de segredos, Orquestrador Maestro ([página própria](maestro.md)) e **Iniciar com o sistema**, que vem desligado.

> [!NOTE]
> **Iniciar com o sistema** foi conferido no Linux, onde cria e remove a entrada de autostart. Windows e macOS ainda não foram validados.

### Conectores MCP

O Calango já roda conectores MCP e aplica regras de autorização às ferramentas de escrita expostas por seu gateway. A fronteira dos comandos nativos e a homologação real permanecem em #113/#54/#57. O cadastro e a configuração das permissões continuam na API (`/v1/connectors` e `/v1/agents/{id}/tools` em [`api/openapi.yaml`](../../api/openapi.yaml)). Em **Configurações > Conectores MCP**, veja o nome e o transporte dos conectores cadastrados. **Testar catálogo** consulta a contagem de ferramentas sem executá-las; o teste pode iniciar o processo de um conector local já configurado. Essa tela não cadastra conectores, não configura permissões nem aprova ações de escrita.

## Fases futuras

- Instalador Windows assinado, macOS notarizado e homologação de distribuição. Há instalador Windows interno não assinado e pacotes Linux integrados; não representam uma release pública. A validação dos pacotes em Pop!_OS segue pendente.
- Cadastro de conectores pelo app, catálogo com OAuth (v0.7.0).
- Mais providers: OpenCode e outros (v1.0.0).

## Veja também

- [Linha de comando](linha-de-comando.md): agentes, mensagens e execuções por script.
- [Privacidade](privacidade.md): onde ficam os dados.
- [`DEV/BACKUP_RESTORE.md`](../../DEV/BACKUP_RESTORE.md): backup antes de atualizar.

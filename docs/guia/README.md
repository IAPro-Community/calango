# Guia do Calango

Guia em pt-BR para quem vai usar o Calango. Cada página separa o que **já funciona** do que **vem em fases futuras**.

> [!IMPORTANT]
> O Calango está na fase 1 (MVP desktop local), ainda sem versão publicada. Hoje ele roda a partir do código-fonte. O instalador e o app de celular ainda não existem para o público.

| Página | Assunto |
|---|---|
| [Piloto Web](piloto-web.md) | jornada do candidato, aprovação e feedback; não é release pública |
| [Primeiros passos](primeiros-passos.md) | instalar a partir do código, conectar um modelo, criar o primeiro agente |
| [Pareamento de dispositivos](pareamento.md) | códigos de pareamento, escopos e revogação |
| [Calango no VPS](vps.md) | imagem Docker, chave do cofre, volume de dados e TLS |
| [Orquestrador Maestro](maestro.md) | instalar, vincular a agentes e atualizar |
| [Linha de comando](linha-de-comando.md) | usar o Calango por script e expor o controle por MCP |
| [Privacidade](privacidade.md) | o que fica guardado, onde fica e o que sai da máquina |

## O que existe em cada fase

| Recurso | Situação |
|---|---|
| App desktop (agentes, conversas, aprovações, rotinas, consumo, configurações, auditoria) | disponível, a partir do código |
| Contas Codex (login do Codex CLI), Claude Code (login do CLI) e Anthropic (chave de API) | integradas; homologação com contas reais pendente (#53) |
| Projetos com worktree por tarefa, alterações e editor | integrado; uso com agentes em paralelo ainda pendente (#90) |
| Modelos portáteis de agentes e skills propostas | só pela API, sem tela |
| Conectores MCP | Em **Configurações > Conectores MCP**, veja o nome e o transporte dos conectores já cadastrados. **Testar catálogo** consulta a contagem de ferramentas sem executá-las; com um conector local, o teste pode iniciar o processo configurado. Cadastro e permissões permanecem na API; esta tela não aprova ações de escrita. |
| Cofre de segredos criptografado | disponível |
| Pareamento de dispositivos por API e tela desktop com QR Code | integrado; cliente móvel pendente |
| Imagem Docker para VPS | build, volume, instalador e Compose/Caddy testados em ambiente controlado; publicação e homologação pública pendentes |
| Maestro no VPS | variante `maestro` validada para instalação e atualização; inclui o Codex CLI, sem conta (ADR 0030) |
| Instalador Windows | artefato interno não assinado; homologação final pendente |
| Pacotes Linux e macOS | .deb/AppImage Linux integrados; DMG configurado, assinatura/notarização e homologação macOS pendentes |
| Aplicativo de celular | fase 2 |
| Desktop conectado a um nó remoto, execução PC/VPS | fase 3 |
| Terminal, preview, browser interno e importação de skills | fundações integradas; controle por agente e ADE completo ainda pendentes |
| Web pessoal | integrado na `develop` (#214): conversa, rotina diária, aprovações e E2E com provider fake; o cliente só entra no binário depois de `npm run web:build`; TLS, provider real e piloto de sete dias pendentes |
| Canais e computer use | fases futuras; não são recursos do piloto |

## Como este guia é mantido

- Os comandos originais foram executados no Linux em 25/11/2026, sobre `develop` em `5a11c81`. Em 18/12/2026, sobre `develop` em `ea97d78`, os comandos de pareamento, token, VPS (imagem, chave, volume, recriação do contêiner), Maestro e piloto Web foram executados de novo num ambiente local limpo, com provider fake. Ficaram sem nova execução: o app desktop com tela (`desktop:start`), Windows e macOS, o instalador `deploy/install.sh` e o acesso por TLS.
- A cada milestone, quem fechar a milestone revisa a tabela acima e as seções "Fases futuras" de cada página.
- Detalhes de engenharia ficam em [`DEV/`](../../DEV/INDEX.md). Este guia aponta para lá em vez de repetir.

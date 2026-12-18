# Inventário vivo Linux

Snapshot remoto: 102 issues / 25 PRs Calango; 14 issues / 6 PRs SDK. Fonte privada: `../.overnight/run-SK1yeYoh/`. PR Calango #315 integrado em develop `024a888aa160c443ab2f466605b7a261c82d249f` após o inventário de partida. Classificação em andamento; diagnóstico não significa aceite.

## Provas desta execução

- SDK `14b4a614ed6838dd6574b632d59da8562bc9c617` publicado na branch de integração e SHA remoto confirmado. `go vet ./...` e `go test -count=1 ./...` passaram em Go 1.23.12, 1.25.14 e 1.26.12; `go test -race -count=1 ./...` passou em 1.26.12. O consumidor resolveu a pseudo-versão `v0.0.0-20261218215205-14b4a614ed68` externamente e `go mod verify` passou.
- PR #270 incorporado preservando owner e histórico. API/devices passaram com race. PR #269 incorporado; handshake TLS verificado, sessões cruzadas, CSRF e isolamento passaram.
- PR #313 escolhido em lugar do stack #262; journal, gateway, conversas, API e CLI passaram com race. PR #306 incorporado; falha agendada, restart e ocorrência seguinte sem duplicação passaram.
- PR #282 incorporado; UI kit: 47 testes passaram. PR #308 incorporado; geração i18n sem drift. PR #307 incorporado como guia revisado, sem converter sua evidência histórica em prova atual.
- Baseline antiga E2E e matriz SDK não são provas válidas: um `env` pessoal sombreava o executável do sistema e retornava sem executar comandos. Corrigida resolução nos wrappers; E2E real em execução. O teste PTY passou após usar o utilitário padrão. Nenhuma configuração pessoal foi alterada.
- PR #309 incorporado para a próxima execução de alto contraste e zoom; ainda não validado neste candidato.


| Repositório | Tipo / número | SHA | Critério | Estado | Evidência / lacuna / próxima prova |
|---|---|---|---|---|---|
| calango | issues #1 | — | Implantar governança de desenvolvimento do Calango v1.0 | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #31 | — | [Épico F1] Assistente local utilizável | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #32 | — | [Épico F2] Assistente conectado ao celular | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #33 | — | [Épico F3] Execução híbrida e monetização | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #34 | — | [Épico F4] Ambiente de desenvolvimento ADE | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #35 | — | [Épico F5] Browser e computer use | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #36 | — | [Épico F6] Canais e colaboração | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #37 | — | [Épico X] Qualidade, lançamento e conformidade | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #38 | — | [Épico F7] Expansão pós-V1 | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #39 | — | [F1-T25a] Empacotar e validar instalador Windows assinado | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #40 | — | [F1-T25b] Empacotar e validar desktop Linux e macOS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #41 | — | [F1-GATE] Sprint final: validar desktop Electron no Windows após o MVP do núcleo | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #42 | — | [D1b/Q27a] Concluir revisão jurídica e identificação do projeto | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #43 | — | [Q03/D5] Decidir transporte remoto e direitos de uso comercial | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #44 | — | [Q27b] Definir domínio, preços e comunicação comercial | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #46 | — | [X-Privacy] Validar exportação e exclusão de dados pessoais | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #47 | — | [X-Docs] Documentar primeiros passos, pareamento, VPS, Maestro e privacidade | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #48 | — | [X-A11y] Auditar acessibilidade por plataforma | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #49 | — | [X-Site] Publicar site e melhorar ícone em tamanhos reduzidos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #53 | — | [F1-T05] Validar provedores reais e interpretar eventos JSONL do Codex | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #54 | — | [F1-T08] Validar aprovação de ação externa ponta a ponta | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #55 | — | [F1-T10/Q13] Validar keyrings nativos Windows e macOS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #56 | — | [F1-T11/Q17] Validar memória real e decidir contexto de captura | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #57 | — | [F1-T12/Q20] Completar integração MCP e durabilidade de resultados | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #59 | — | [F1-T16/Q24] Validar Maestro em sessão real e política de migração | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #60 | — | [F1-T17/Q18] Validar preços e custo real no painel de consumo | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #61 | — | [F1-T18] Completar cobertura de eventos de auditoria | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #62 | — | [F1-T24] Validar bandeja, atalhos e autostart em plataformas reais | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #63 | — | [X-Backup] Validar recuperação de backup e chaves entre versões | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #64 | — | [F2-T01] Implementar pareamento móvel por QR Code | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #65 | — | [F2-T02] Implementar transporte remoto entre dispositivos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #67 | — | [F2-T04] Implementar aplicativo Flutter para celular | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #68 | — | [F2-T05] Implementar Calango Cloud mínimo | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #69 | — | [F2-T06] Implementar relay de notificações APNs e FCM | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #70 | — | [F2-T07] Validar distribuição móvel e requisitos das lojas | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #71 | — | [F2-GATE] Validar aprovação remota pelo celular | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #72 | — | [F3-T01] Publicar imagem multi-arquitetura e instalador VPS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #73 | — | [F3-T02] Implementar replicação de eventos entre nós | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #74 | — | [F3-T03] Implementar execução híbrida PC/VPS/auto | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #75 | — | [F3-T04] Implementar licenças Ed25519 com validação offline | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #76 | — | [F3-T05] Integrar billing web e compras nas lojas | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #77 | — | [F3-T06] Aplicar entitlements no core | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #78 | — | [F3-T07] Exibir estado offline dos nós | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #80 | — | [F3-LEGAL] Publicar termos de uso e política de privacidade | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #81 | — | [F3-GATE] Validar execução híbrida e assinatura Pro | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #82 | — | [F4-T01] Implementar cadastro de projetos ADE | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #83 | — | [F4-T02] Implementar worktree isolada por tarefa | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #85 | — | [F4-T04] Implementar editor Monaco e árvore de arquivos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #86 | — | [F4-T05] Integrar GitHub ao fluxo ADE | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #89 | — | [F4-SHELL] Definir política de comandos do terminal ADE | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #90 | — | [F4-GATE] Validar duas tarefas paralelas no ADE PC e VPS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #92 | — | [F5-T02] Implementar controle de browser por agente e intervenção humana | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #93 | — | [F5-T03] Detectar barreiras de navegação e solicitar intervenção | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #94 | — | [F5-T04] Implementar browser headless no VPS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #95 | — | [F5-T05] Implementar computer use local com consentimento | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #96 | — | [F5-T06] Implementar controle remoto de tela pelo celular | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #97 | — | [F5-MAC] Orientar permissões de acessibilidade e gravação de tela no macOS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #98 | — | [F5-GATE] Validar intervenção humana no navegador | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #99 | — | [F6-T01] Implementar canais, threads e menções | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #100 | — | [F6-T02] Implementar roteador de agentes para canais | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #101 | — | [F6-T03] Implementar membros, papéis e permissões por canal | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #102 | — | [F6-T04] Integrar plano Team ao billing e agentes compartilhados | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #103 | — | [F6-GATE] Validar colaboração com dois membros e três agentes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #104 | — | [F7-T01] Investigar relay próprio como alternativa ao transporte inicial | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #105 | — | [F7-T02] Planejar integração com canais externos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #106 | — | [F7-T03] Planejar entrada e resposta por voz | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #107 | — | [F7-T04] Planejar arquivos e documentos com permissões | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #108 | — | [F7-T05] Planejar marketplace de rotinas e agentes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #109 | — | [F7-GITLAB] Planejar integração GitLab no ADE | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #110 | — | [F1-T05-Claude] Implementar adaptador Claude Code CLI | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #111 | — | [F1-T05-OpenCode] Implementar adaptador OpenCode | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #112 | — | [F1-T05-Antigravity] Implementar adaptador Antigravity CLI | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #113 | — | [F1-Segurança] Validar fronteira de execução e aprovações dos harnesses | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #121 | — | [Harness] Implementar sessões persistentes e reutilização controlada de processos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #122 | — | [MCP] Criar catálogo de conectores com autenticação OAuth | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #123 | — | [Agents] Criar assistente de configuração de agentes por linguagem natural | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #124 | — | [Memory] Propor skills reutilizáveis a partir de padrões de execução | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #125 | — | [Desktop] Implementar atualização automática com rollback seguro | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #126 | — | [X-Performance] Estabelecer benchmarks de latência, memória e consumo | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #127 | — | [Harness] Avaliar e expandir compatibilidade com providers adicionais | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #128 | — | [F1][Epic] Integrar bibliotecas compartilhadas IAPro — AI Control, providers e coordenação | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #132 | — | [F6-SDK] Integrar protocolo compartilhado de comunicação entre agentes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #133 | — | [F6-SDK] Integrar AI Control e HUD compartilhados | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #134 | — | [V1-SDK] Coordenar recursos entre instalações e produtos IAPro | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #175 | — | Design System V1 e modelagem completa do software no Figma | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #187 | — | [Épico] MVP Web do Calango | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #188 | — | [WEB-GATE] Homologar o MVP Web antes de Windows e mobile | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #201 | — | [F1-SDK][QA] Homologar Capacity Monitor e troca segura de contas com providers reais | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #204 | — | [WEB] Implementar acesso individual seguro e shell React no nó de referência | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #205 | — | [WEB] Entregar jornada de conversa e Planejar meu dia com provider real | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #206 | — | [WEB] Entregar agendamento, histórico e aprovação na jornada do piloto | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #207 | — | [Tasks] Implementar Board de tarefas persistentes e execuções correlacionadas | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #216 | — | [Assistente][Pós-MVP] Monitoramento proativo por mudança e retomada por evento | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #217 | — | [Assistente][Pós-MVP] Identidade pessoal e central de atenção contínua | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #218 | — | [Assistente][Pós-MVP] Importar e exportar templates portáveis de agentes e equipes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #219 | — | [Integração][Pós-MVP] Expor CLI headless e servidor MCP de controle do Calango | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #220 | — | [UX][Pós-MVP] Organizar agentes e conversas como contatos de trabalho | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #255 | — | [F1-QA] Isolar os E2Es do Electron em display virtual | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #285 | — | [BETA-LINUX] Homologar o beta interno no Pop!_OS antes de Windows e macOS | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #286 | — | [Criação] Definir e provar geração de imagem com custo e artefato persistentes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #287 | — | [ADE] Definir deploy de projeto em VPS com aprovação e rollback | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | issues #289 | — | [Beta Linux] Tornar conectores MCP configurados visíveis e testáveis no Desktop | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| calango | pulls #252 | cd659105c4fb59263f6ddebf3d3cdc3bc8a2a5bd | test(deps): homologar candidato integrado do IAPro-SDK | diagnóstico | Pins alternativos; escolher somente o SHA SDK efetivamente validado. |
| calango | pulls #262 | 206ef3fa4d727f5bb58ae9b4f0828bd49ede8259 | fix(ledger): persistir tentativas de consumo e bloquear restart inseguro | posterior | Comparar delta com port #313; selecionar um único journal; não integrar stack inteiro. |
| calango | pulls #269 | cdeadff1b67a6426df59f7d3bf02a2ee59cc61f9 | test(web): validar isolamento entre instâncias HTTPS (#204) | diagnóstico | Head congelado em refs/overnight/pr-269; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #270 | 7b76df691b9ec13da0ba9c839c5d1fbab739090a | fix(web): encerrar streaming após revogação de sessão (#204) | diagnóstico | Head congelado em refs/overnight/pr-270; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #274 | 4242ae69528597caa9e6d7f4933ed72e42cfe85c | docs(a11y): registrar D14 como não reproduzido (#48) | diagnóstico | Head congelado em refs/overnight/pr-274; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #275 | 3bfb0a7671a5e587fc889c760ca8c449b2705b1f | fix(deps): atualizar pin oficial validado do IAPro-SDK (#128) | diagnóstico | Pins alternativos; escolher somente o SHA SDK efetivamente validado. |
| calango | pulls #277 | 8e2dead0d38f836199714706df186329630ae874 | fix(deploy): permitir configurar Web do Calango atrás de TLS (#188) | diagnóstico | Head congelado em refs/overnight/pr-277; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #282 | 63c06fafdf1c373d7b6c04e70360e0c5541c94ff | fix(a11y): garantir contraste do foco em ambos os temas | diagnóstico | Head congelado em refs/overnight/pr-282; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #283 | 1e11be04c3f2433e975aea3d6913d64f1f22f7fb | test(ci): conferir integridade do pacote instalado no Windows | diagnóstico | Head congelado em refs/overnight/pr-283; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #294 | 2542ece873a6e878a39526b8165368e78b481cb5 | test(linux): validar reinstalação entre builds distintas do .deb | diagnóstico | Head congelado em refs/overnight/pr-294; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #295 | 8797d53764213b54f571f5ccdc2e07e4014cd223 | docs(ade): definir plano de deploy, aprovação e rollback | diagnóstico | Head congelado em refs/overnight/pr-295; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #296 | b38216a84a9e0e38a33473d38d0e58c225618900 | docs(mídia): propor contrato para uma imagem com teto e retomada | diagnóstico | Head congelado em refs/overnight/pr-296; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #300 | 61c78452abf6f0b202934f4c6487ce851daa9963 | test(desktop): comparar inicializações frias do Electron | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| calango | pulls #301 | 768631135eb8040cdd04857f3fa59739e092aa57 | test(desktop): observar a primeira navegação no fluxo real | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| calango | pulls #302 | 8b946a2f4beb3b6447afb151e1025e8d888c2c1d | NÃO INTEGRAR: experimento de inicialização eager do Electron | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| calango | pulls #304 | dc476d29ad2708ce13394a37d691675b65da0296 | NÃO INTEGRAR: experimento Electron Headers sem wrapper | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| calango | pulls #306 | c5631fde66499c4aa3a084acbb89e33996a9f1e9 | test(api): provar falha e reinício de rotina agendada sem repetir execução (#206) | diagnóstico | Head congelado em refs/overnight/pr-306; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #307 | 91f59536969e8f71f3db9079e2132a59a6e9a99f | docs(guia): corrigir os guias após executar os passos em ambiente limpo (#47) | diagnóstico | Head congelado em refs/overnight/pr-307; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #308 | 4fdf871315efeeb035b8df16195c437154bd3574 | fix(i18n): corrigir o aviso do perfil Codex do Maestro nas Configurações (#47) | diagnóstico | Head congelado em refs/overnight/pr-308; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #309 | d0872f396d13a021f1e1fa45979276f701979099 | test(desktop): cobrir alto contraste e zoom de 200% nas 11 telas | diagnóstico | Head congelado em refs/overnight/pr-309; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #310 | 29322d41888552b78ca4fec58b973096febb626b | ci(release): embutir a chave pública de licença na release (#75) | diagnóstico | Head congelado em refs/overnight/pr-310; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #311 | 221217cf5cc8c7bc11a083433c8d5b91be84c0b3 | docs(adr): propor a senha de administrador do VPS (#72) | diagnóstico | Head congelado em refs/overnight/pr-311; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #313 | dba894ba4671ad98a5d005f54bc3a69ddec3fc70 | fix(ledger): portar o journal durável de tentativas de uso | diagnóstico | Head congelado em refs/overnight/pr-313; revisar delta e destino; checks históricos não substituem prova local. |
| calango | pulls #316 | 63cae5a9d3ea47c783aebce970eae881d8958075 | RASCUNHO / NÃO INTEGRAR: preflight descartável AT-SPI | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| calango | pulls #317 | 1de80fadbd24983d0085cb432e5fc641b328b8bf | RASCUNHO / NÃO INTEGRAR: observador do Calango instalado | posterior | Somente diagnóstico; não integrar workflows experimentais. Extrair observações relevantes para cold start. |
| IAPro-SDK | issues #1 | — | [S0] Homologar fundação, proveniência e compatibilidade do SDK | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #2 | — | [S1–S2] Extrair provider specs, autenticação, contas e probes de quota | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #3 | — | [S3] Compartilhar routing, troca segura de contas e continuidade de runtime | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #4 | — | [S4] Extrair protocolo de comunicação e delegação entre agentes | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #5 | — | [S5] Compartilhar AI Control, Capacity, Cost e HUD | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #6 | — | [S6] Integrar consumidores e prevenir divergência entre produtos | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #13 | — | [Provider Manager] Centralizar ecossistema de providers no SDK e eliminar duplicações | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #14 | — | [Provider Manager] Ciclo de vida de contas, autenticação e identidade verificada | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #15 | — | [Provider Manager] Adapters completos, sessões e catálogo por provider | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #16 | — | [Provider Manager] Catálogo dinâmico, instalação e UI compartilhada | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #17 | — | [Toolchain] Alinhar Go mínimo com consumidores e auditar dependências MCP | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #20 | — | [Epic] Git & Worktree Infrastructure compartilhada | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #24 | — | Remote Connect — descoberta autenticada de endpoints persistentes (piloto Nexus) | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | issues #36 | — | [P0] Gate de paridade Nexus × SDK antes da integração Remote Connect | diagnóstico | Critérios e discussão coletados; confrontar implementação e testes antes de aceitar. |
| IAPro-SDK | pulls #32 | 92daac1a09c61c8a365b63eb8d4ad150b3afe7c3 | feat(providers): catálogo de modelos compartilhado com fonte e escopo | diagnóstico | Head congelado em refs/overnight/pr-32; revisar delta e destino; checks históricos não substituem prova local. |
| IAPro-SDK | pulls #33 | 19dc5fba2b934bd3e644670e9cb0d3317aca29e3 | feat(opencode): runtime JSONL experimental com verificação terminal | diagnóstico | Head congelado em refs/overnight/pr-33; revisar delta e destino; checks históricos não substituem prova local. |
| IAPro-SDK | pulls #34 | 7168451dcf755c3b7a0fd59aa47ff32d98b250f5 | feat(remoteconnect): mutual peer proof and bounded single-use challenges | diagnóstico | Head congelado em refs/overnight/pr-34; revisar delta e destino; checks históricos não substituem prova local. |
| IAPro-SDK | pulls #35 | f9e16da9e1df23ab7d13fd14da582674e53eb393 | feat(ui): shared Remote Connect components and frontend architecture | diagnóstico | Head congelado em refs/overnight/pr-35; revisar delta e destino; checks históricos não substituem prova local. |
| IAPro-SDK | pulls #37 | 9a6f44767d4cd4bcfbc06214814399df6fdaa55c | docs: Nexus SDK ownership and parity audit (#36) | diagnóstico | Head congelado em refs/overnight/pr-37; revisar delta e destino; checks históricos não substituem prova local. |
| IAPro-SDK | pulls #41 | 84e1cbe7c24a48833ec2e623d371e95a65aa666e | fix(sdk): keep provider alias argv pairs intact | diagnóstico | Head congelado em refs/overnight/pr-41; revisar delta e destino; checks históricos não substituem prova local. |

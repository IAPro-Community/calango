# Rastreabilidade do Design System e revisão visual (#175)

Snapshot de auditoria: develop `788279e` (30/11/2026). Os IDs abaixo foram conferidos no manifesto versionado. A existência de componente/rota não prova aderência visual ou aceite funcional. A inspeção recente limitou-se ao frame D1 Dark; mantenha status visual PENDENTE até comparação humana completa. Páginas oficiais: [Design System](https://www.figma.com/design/vnna5rthWR8aXWBRYo85Tb?node-id=0-1), [Desktop](https://www.figma.com/design/vnna5rthWR8aXWBRYo85Tb?node-id=6-2), [Mobile](https://www.figma.com/design/vnna5rthWR8aXWBRYo85Tb?node-id=6-3).

| Frame | ID | Implementação / seção | Issue(s) | Presença funcional |
|---|---|---|---|---|
| D1 Dark | 9:7 | desktop ConversationsScreen; Web #/conversations e shell responsivo | #204, #205, #54 | presente; shell #204 implementado, validação de paridade pendente |
| D1 Solar | 9:164 | mesma tela, tema light | #175, #205 | presente |
| D2 Para Você | 9:321 | desktop ApprovalsScreen; Web #/today e #/approvals | #206, #217 | parcial: briefing desktop |
| D3 Agentes | 9:462 | desktop AgentsScreen; Web agente preparado | #123, #205 | parcial no Web |
| D4 Rotinas | 9:641 | desktop RoutinesScreen; Web TodayScreen | #206 | presente |
| D5 Uso/Memória/MCP | 9:823 | desktop UsageScreen/SettingsScreen; custo Web | #56, #57, #60 | parcial |
| D6 Cofre/Auditoria/QR | 9:992 | desktop AuditScreen/DevicesScreen/SettingsScreen | #55, #61, #64 | parcial |
| A1 Híbrido | 14:42 | sem tela integrada comprovada | #74, #81 | futuro |
| A2 ADE | 14:98 | TerminalScreen e browser, sem ADE completo | #82–90 | parcial |
| A3 Browser | 14:172 | BrowserScreen | #91–94 | parcial |
| A4 Computer use | 14:223 | sem tela integrada comprovada | #95–98 | futuro |
| A5 Canais | 14:272 | sem tela integrada comprovada | #99–103 | futuro |
| M1 QR | 11:7 | tema/SDK Dart, app não comprovado | #64, #67 | futuro |
| M2 Nós | 11:26 | idem | #67, #78 | futuro |
| M3 Push | 11:82 | idem | #69 | futuro |
| M4 Aprovação | 11:113 | idem | #71 | futuro |
| M5 Inbox | 11:169 | idem | #67, #217 | futuro |
| M6 Conversas | 11:226 | idem | #67 | futuro |
| M7 Rotinas | 11:274 | idem | #67, #207 | futuro |
| M8 Configurações | 11:346 | idem | #67 | futuro |
| M9 Controle remoto | 11:399 | idem | #96 | futuro |

Web login e a jornada Planejar meu dia são adaptações do piloto; referenciar D1/D2/D4 e registrar a modelagem específica quando não existir frame. Desktop usa `apps/desktop/src/renderer/screens`, Web usa `apps/web/src/screens`; o kit comum fica em `packages/ui/src`. Não usar uma tela futura como blocker do MVP.

## Regressão visual

- Para cada mudança de UI, registrar na issue/PR o frame e node-id usados, os componentes/tokens/i18n reutilizados, divergências aprovadas e os estados/viewport cobertos. Se o Figma estiver inacessível, registrar como pendência e usar apenas o manifesto/catálogo versionado; não inferir aceite.
- Na #204, o shell Web e o fluxo de conversas foram adaptados a partir de D1 Dark; testes Web cobrem seleção inicial e criação de conversa. A tela de pareamento foi aberta localmente em perfil descartável. Nenhuma dessas verificações substitui a comparação de D1–D6, estados autenticados ou aceite visual humano.

- O teste de contrato estático roda em `contracts:check` e no job generated-contracts. Verifica IDs oficiais, caminhos, cores fora do tema e integração do pacote. Valores dimensionais existentes (larguras de layout, tamanhos tipográficos arbitrários) não são automaticamente reprovados por esse teste; auditar e migrar para escala compartilhada incrementalmente após comparar Figma, sem alterar dimensões aprovadas.
- `npm run desktop:e2e` captura a jornada Web em dark/solar e quatro larguras (320/390/768/1440) e percorre as 11 áreas Electron nos dois temas para evidência de overflow horizontal. O catálogo também é capturado em ambos os temas por `catalog.spec.ts`, com Chromium, viewport 1440×900, fontes prontas, animações desativadas e locale fixo. Na aba **Actions**, baixe o artefato `web-design-evidence` do commit em revisão: ele contém as capturas do Web, do catálogo e das 11 áreas do Electron em dark/solar (`desktop-<área>-<tema>.png`). Em execução bem-sucedida, a CI exige as 22 capturas Electron. Em execução com falha, o artefato pode ser parcial; não o use como prova de cobertura completa. As capturas não constituem aceite visual humano. Usar fixtures, nunca dados pessoais.
- O arquivo `apps/desktop/e2e/visual-baseline.json` inicia em capture: não existe baseline homologada e nenhuma imagem deve ser promovida automaticamente. Comparar capturas reais com Figma, registrar frame/versionamento, divergências, SHA e responsável em #175. Para aprovar o catálogo, executar em Linux com a versão Chromium/Playwright da CI: `npm exec --workspace apps/desktop -- playwright test catalog.spec.ts`. Copiar as capturas revisadas para `apps/desktop/e2e/catalog.spec.ts-snapshots/catalog-dark-linux.png` e `catalog-light-linux.png` (ou o caminho informado por `testInfo.snapshotPath` para a configuração vigente). Alterar status para approved, preencher reviewedBy e evidence e incluir os dois PNGs no PR. O teste em Linux exige ambos os arquivos e compara com maxDiffPixelRatio 0.005; mudanças legítimas precisam nova revisão, não aumento arbitrário da tolerância. Em outros SOs somente captura por diferença de renderização.
- Antes de fechar #175, comparar frames D1–D6, catálogo e Web nas larguras suportadas, estados essenciais, teclado, contraste e zoom. Estender baseline aos fluxos estáveis conforme revisão. Não declarar regressão visual de toda aplicação coberta pelo catálogo.

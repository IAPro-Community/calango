# DESIGN.md — Contrato obrigatório de interface do Calango

Escopo: qualquer mudança visual, de interação ou de acessibilidade em Web, Electron, Flutter e site. Este documento é normativo para humanos e agentes. Não é uma nova identidade visual: aplica o Design System V1 existente.

## Fontes de verdade

- [Tokens](packages/tokens/tokens.json): primitivas de marca, escalas e valores compartilhados; gerar artefatos pelos scripts existentes.
- [Design System V1](DEV/DESIGN_SYSTEM_V1.md), [styleguide](DEV/STYLEGUIDE.md), [marca](DEV/BRAND/BRAND.md), [manifesto Figma](packages/tokens/figma-manifest.json).
- [Figma oficial](https://www.figma.com/design/vnna5rthWR8aXWBRYo85Tb) e [FigJam](https://www.figma.com/board/1Ndfzz7qgPHxLFbA9iEDr6): referência de variantes, telas e fluxos, não autorização para inventar telas ou capacidades.
- [ADR 0025](DEV/ADR/0025-ui-kit-desktop.md): kit React em `apps/desktop/src/lib`, shadcn/Tailwind 4, tema semântico em `src/lib/styles/theme.css`, alias `@`, catálogo `apps/desktop/catalog.html`.
- [ADR 0024](DEV/ADR/0024-sdk-dart-e-tema-flutter.md): tema e SDK Flutter gerados; não editar artefatos gerados à mão.
- [i18n](packages/i18n/messages.json): pt-BR, en e es; textos de interface pertencem ao catálogo.

Se o Figma não estiver acessível, usar as referências versionadas e catálogo local. Registrar lacunas de modelagem, nunca inventar aprovação visual. Em conflito entre fonte visual e contrato de segurança/acessibilidade, preservar o contrato e registrar a divergência em #175.

## Regras de implementação

1. Reusar Button, Badge, Card, Field/Input/Select/Textarea, NavItem, NodePill, PageHeader, ApprovalCard e StatCard existentes quando aplicáveis. Antes de criar componente, procurar variante no kit; extensão deve ser reutilizável, tipada e demonstrada no catálogo.
2. Web e Electron devem compartilhar o mesmo kit React e tema. Quando necessário, extrair de `apps/desktop/src/lib` para um pacote compartilhado por migração incremental, preservando API, aliases, catálogo e testes. Não copiar a biblioteca para um segundo kit nem importar Electron/IPC em componentes Web. Separar transportes e lógica de domínio de componentes visuais.
3. Usar tokens semânticos `--cl-*` e primitivas `--calango-*` na camada apropriada. Não introduzir cores hex/rgb, espaçamentos, raios, sombras ou fontes arbitrárias em telas; exceções de infraestrutura visual devem ser justificadas e localizadas no tema. Evitar CSS global novo, estilos inline decorativos, reset incompatível e duplicação de variantes. Respeitar a camada legacy do ADR.
4. Dark e Light Solar são obrigatórios; respeitar preferência do sistema, persistência de tema e primeira renderização sem flash. Fontes oficiais: Bricolage Grotesque (títulos), Instrument Sans (interface), JetBrains Mono (identificadores/código). Bundled/offline, sem buscar fontes em CDN.
5. Usar ícones e ativos oficiais existentes, preservar proporções da marca. Sem rebranding, gradientes gratuitos, glassmorphism genérico, ícones decorativos excessivos, animações que bloqueiem ações ou aparência de dashboard genérico.
6. Web responsiva: layout funcional por teclado e toque; evitar overflow horizontal a 390 px e adaptar navegação para espaço disponível. Não reproduzir desktop como imagem fixa. Mobile usa o tema Flutter gerado, não uma segunda paleta.
7. Toda operação com I/O deve distinguir carregando, vazio, sucesso, erro, indisponível e reconexão quando aplicáveis. Estado de provider/cota/custo desconhecido nunca vira zero ou saudável. Aprovação mostra ação e alvo exatos, digest e decisão separados do recibo; negativa ou timeout não simula sucesso. Não permitir novo dispatch por mera consulta.
8. Acessibilidade WCAG 2.2 AA como meta de implementação: nome acessível, foco visível, navegação por teclado, ordem lógica, labels/erros associados, contraste nos dois temas, status não dependente só de cor, alvos adequados e prefers-reduced-motion. Não declarar conformidade global sem auditoria. Sem segredos em UI, screenshots, logs ou fixtures.
9. Interface em pt-BR, en e es pelo i18n existente. Sem strings de produto hardcoded em componente. Erros técnicos sanitizados e orientados à recuperação. Não implementar engine, credenciais, autorizações ou política de execução no cliente.

## Gate de entrega visual

Para cada PR visual, registrar telas/variantes do manifesto ou motivação para extensão, componentes reutilizados, mudanças de tokens e testes executados. Verificar catálogo em dark/solar, keyboard/focus/contrast, resolução desktop e mobile aplicável; incluir screenshots locais sanitizadas ou evidência reproduzível. Executar `npm run contracts:check`, `npm run test:renderer -w apps/desktop`, `npm run typecheck -w apps/desktop` e os testes/build do cliente afetado. Rodar `npm run quality` na integração e E2E relevante. Não reduzir gates ou desabilitar testes para passar.

Se uma nova variante for realmente necessária: primeiro implementar no kit, adicionar teste e exemplo de catálogo, depois consumir na tela. Alteração de token deve atualizar fonte e geração, não somente CSS/Dart de saída. Registrar aceite visual humano em #175; uma CI verde não substitui esse aceite.

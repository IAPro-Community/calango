# AGENTS.md — Calango

Assistente pessoal com core Go, desktop Electron, mobile Flutter e execução em PC/VPS.

## Antes de codificar

1. Leia GOVERNANCE.md e CONTRIBUTING.md.
2. Leia issue atribuída, critérios, dependências e PRs.
3. Consulte DEV/INDEX.md, arquitetura, ADRs e especificações do módulo relevante. Para qualquer mudança de UI/UX, leia e cumpra design.md; reusar o Design System oficial é obrigatório. Para execução overnight delegada, siga DEV/OVERNIGHT_MVP.md.
4. Confirme Ready e responsável humano. Use branch da issue a partir da develop e worktree isolada por sessão; PR para develop. Promoção develop → main por PR humano. Não carregue todo DEV/ nem assuma trabalho alheio.

## Regras obrigatórias

- Código original: agentes.chat é referência somente de leitura; não copiar código, textos, testes ou assets. ADR 0006.
- IAPro-SDK e Nexus: nunca replicar no host lógica que é (ou deve ser) do SDK ou do Nexus; consumir via interface pública e propor patches em DEV/SDK_PATCH_PROPOSALS.md. Regra completa em DEV/REGRAS_SDK_NEXUS.md.
- Maestro: consumir pacote npm oficial (ADR 0009), sem copiar repositório; manter NOTICE.
- AgenticOS: somente módulos autorizados no ADR 0011, reescritos em Go/TS/Dart com atribuição; preservar NOTICE e third_party/agenticos/.
- Binário calango em cmd/calango; clientes não executam agentes, acessam a API.
- Chamadas de modelo passam pelo gateway com orçamento e registro de custo.
- Ações sensíveis exigem aprovação; segredos nunca vão ao cliente ou logs.
- Migrações imutáveis; novas decisões arquiteturais exigem ADR.
- Commit/push/PR somente com autorização delegada na branch da issue. Nunca push direto na main ou develop, autoaprovação, bypass, merge ou publicação autônoma.
- AGPL-3.0, CLA, verificação de licenças antes de adicionar dependências.
- Português brasileiro em issues, PRs, revisões, commits e documentação operacional; preservar identificadores e contratos técnicos. Interface por packages/i18n.

## Comandos

```bash
go vet ./...
go test ./...
go run ./cmd/calango
npm run typecheck -w apps/desktop
npm run build -w apps/desktop
npm run test:main -w apps/desktop
```

## Qualidade obrigatória

Após integração do PR #114 (issue #51), executar na raiz `npm ci`, `npm run format`, `npm run lint` e `npm run quality` antes de solicitar revisão; CI não corrige fontes. `npm run lint:fix` apenas para correções seguras, com revisão do diff. Não editar arquivos gerados nem suprimir regras globalmente. Consulte DEV/QUALIDADE.md; enquanto PR #114 estiver aberto, execute os checks existentes e relate limitações.

## Após trabalhar

Registre escopo, comandos, resultados reais, limitações e próximos passos na issue/PR. Atualize ADR/especificações quando afetados. Não atualize rotineiramente ACTIVE/HANDOFF/WORKLOG/VERIFY globais ou checkboxes do roadmap; preservar legados durante transição. Solicite revisão humana independente para promoção à main. Na develop, a revisão humana é opcional e o quality-gate é obrigatório. Não encerre issue antes do aceite.

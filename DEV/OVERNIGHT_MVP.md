# Plano de execução overnight — Calango v0.2.0

Referência inicial: develop 2557e238a92eb9cbe7207dde4da8789aec9eecbb (29/11/2026), atualizar no início. Repositórios IAPro-Community/calango e IAPro-Community/IAPro-SDK; Nexus é consumidor, não dependência do Calango. Objetivo: máximo de entregas funcionais verificadas até o mínimo do núcleo e preparação/entrega do piloto Web. Não maximizar contagem de issues fechadas.

## Autoridade e limites

Leia AGENTS.md, GOVERNANCE.md, CONTRIBUTING.md, design.md, DEV/ONDAS_DE_ENTREGA.md, DEV/QUALIDADE.md e as issues atuais. Esta sessão delega implementação, testes, commits e PRs nos recortes autorizados. Não concede aprovação humana, alteração permanente de governança, acesso a dados de participantes, uso pago ou publicação. Autorização anterior de merge antes da revisão foi pontual; mantenedor pode autorizar explicitamente integração de candidato específico. Sem isso, parar no PR pronto com CI e revisão solicitada, nunca desabilitar proteção, autoaprovar ou publicar main. Não executar provider real sem autorização, perfil dedicado e orçamento explícitos; fixtures/ambientes descartáveis são padrão. Não usar dados reais, tokens de produção, serviços externos de escrita ou simular homologação.

## 0 — Preflight (primeiros 20–30 min)

Orquestrador (não é um quarto subagente) verifica git status, fetch, origin/develop, PRs e branches dos dois repos, CI, issues/milestones, autoria/responsáveis e comentários. Não confiar na lista antiga se mudou. Verificar #213 (consulta MCP/esperas; HEAD pode ter avançado), #190 (proposta de governança isolada; não misturar), #212 integrado e SDK #12 integrado com pin 94e05c07c1e8 ou sucessor validado. Não recriar #130/#131, #180, #156/#160/#162 nem outros recortes fechados. Conferir #193, #120, #47 e #175 pelo código e evidências, não só título. Se #213 já integrado, usar develop; se pendente, absorver apenas snapshot exato depois de revisar/testar e coordenar com autor. Não fechar original antes de integração comprovada. Branch histórica com squash exige prova do delta, não ahead_by. Preservar refs de conteúdo ainda incerto.

Preparar worktree local limpa baseada na develop atual e uma branch remota de integração temporária integration/overnight-mvp (candidato existente no PR #214; reaproveitar este, não criar outra branch remota). Cada subagente recebe worktree/branch LOCAL exclusiva, a partir do mesmo SHA; não publicar três PRs concorrentes. Coordenador integra commits pequenos serialmente na branch única, resolve conflitos e reroda testes. Não forçar push, nunca push direto em main/develop. Não executar git clean/reset --hard em trabalho alheio; preservar autoria e alterações úteis. Se alteração do SDK for necessária, usar um único PR próprio no SDK, integrar/validar antes de atualizar pin dos consumidores; preservar API e consumidores Nexus, sem modificar Nexus fora da autorização. Se SDK bloqueado, continuar recortes independentes e não esconder fork de dependência local.

## 1 — Três subagentes e ownership

### A — Core, MCP, segurança (caminho crítico)
- A1 #57/#54: auditar implementação atual, incluindo #213. Persistir resultado de escrita MCP criptografado com envelope/keyring existente, sem usar vault público como catálogo de resultados. Definir escopo owner/agent/run/approval, limites de tamanho, TTL/limpeza, AAD e rotação de chaves; nova migração imutável. Acoplar resultado e recibo/auditoria atomicamente ou registrar conclusão com resultado indisponível de forma explícita. Crash antes/depois do efeito e falha de commit nunca implicam retry automático. Consulta autorizada após reconexão/restart sem ressuscitar turn token; separar política de acesso cross-run (negar até definida), endpoint/SDK apenas se necessário. Testar duas identidades, grants revogados, payload inválido, TTL, corrupção, restart, rotação, concorrência, negação e efeito único. Reaproveitar approval_result e estado de espera se já implementados. Credenciais MCP via cofre/referências, não URL/args/logs; não ampliar OAuth #122 sem necessidade.
- A2 #113: matriz capacidades Codex/Anthropic, fronteira native commands/filesystem/network/MCP, cancelamento/descendentes, orçamento real vs reserva e fallback pré-saída; fail closed quando capacidade não comprovada. Corrigir código e testes, não só docs. Nenhuma promessa de sandbox perfeito.
- A3 #56/#61/#63: verificar memória injetada e escopo, cadeia de auditoria sem segredos, backup/restore entre versões com dados sintéticos; fechar apenas critérios comprovados. #60 junto C: custo conhecido/estimado/desconhecido e tarifas aprovadas, sem inventar valores.
- A4 #31: prova integrada da API/CLI: conversa, rotina idempotente, aprovação, persistência após restart, auditoria e consumo. Se bloqueio real, preparar harness e instrução exata de homologação; não travar B/C. Se houver tempo, #46 exportação/exclusão com escopo aprovado e #59 Maestro/rollback local com fixtures.
- Ownership: internal/approvals, internal/mcpgw, internal/tools, internal/vault, internal/store e migrações, scheduler e rotinas. Alterações em gateway/harness e API compartilhada via contrato acordado com C/B.

### B — Produto Web, UX, Design System
- B1 #175: cumprir design.md, abrir catálogo existente, validar dark/solar, teclado, contraste, estados e responsividade. Não redesenhar marca ou copiar UI. Se Web precisar do kit, extrair implementação existente com imports compatíveis; uma fonte compartilhada. Revisar catálogo e registrar evidência.
- B2 #204: shell React com SDK TS, bridge tipada independente de Electron, build de assets e transporte same-origin HTTPS. Nó de referência atual tem owner fixo; isolamento por instância por participante (DB, workspace, cofre, provider e sessão); não improvisar multitenancy. Link individual de uso controlado, troca por sessão revogável segura, sem token administrativo/provider no browser/URL/log/storage; cookies HttpOnly/Secure/SameSite quando aplicáveis, CSRF/origin, CSP, WS autorizado, rotas de privilégio negadas no servidor. Testes A/B de API e E2E, login/revogação/reconexão. Preparação isolada permitida antes do gate #31/#175; sem abrir acesso externo.
- B3 #205: criar/selecionar agente, fluxo Planejar meu dia a partir de pendências, streaming, histórico, cancelamento, reconexão sem duplicação, custo conhecido/estimado/desconhecido, falha recuperável; provider fake no teste. Usar API/gateway existentes, sem engine paralela.
- B4 #206: agendamento diário/timezone (contrato explícito), pausa/retomada, execução agora, histórico persistido, último plano após reconexão, aprovação/negação em fluxo separado e status de recibo. Coordenar idempotência com A.
- B5 #187/#188: E2E Web completo com browser e daemon real + provider fake; screenshots ambos os temas, viewport 390/768/1440, teclado, erro, desconexão e revogação. Após gates técnicos, preparar implantação autorizada e roteiro piloto de 5 pessoas por 7 dias (4/5 em até 5min, 3/5 em 3 dias distintos). Não simular pessoas nem aceite de 7 dias.
- Se sobrar capacidade e não houver bloqueios Web, #48 recorte acessibilidade e #47 guias reais; #123 somente se ajudar onboarding mínimo sem novo motor. #207 não é gate.
- Ownership: apps/web (se ainda inexistente), React UI/kit compartilhado, apps/desktop/src/lib e componentes, packages/i18n/messages.json e frontend; não editar tokens gerados. Solicitar alterações de API/migração ao A/coordenador; não duplicar regras de negócio.

### C — SDK, conformidade, CI, qualidade
- C1 #53/#117: inventariar adapters efetivos Codex/Anthropic; consumir testes/contratos do SDK, adicionar fixtures incompletas, duplicadas, fora de ordem, cancelamento, streaming, tokens, auth e fallback pré-saída. Sem duplicar parsing/coordenação. Registrar limitações de provider real e roteiro autorizado.
- C2 #113/#60: com A, validar gateway, orçamento, ledger, custos e cancelamento em ambiente descartável, não declarar hard limit sem prova. SDK deve possuir lógica genérica (discovery/auth/quota/runtime/coordenação, cache/identidade); host preserva políticas, persistência, credenciais, UI e auditoria. Se precisar novo recurso genérico, testar no SDK e atualizar pin do Calango depois de integração autorizada.
- C3 #193/#120: confirmar Go 1.25, MCP >=1.4.1, Vite corrigido, lockfiles/NOTICE, matrizes e CI nativa, sem downgrade/suppress. #201 não bloqueia v0.2: não ativar roteamento automático; somente regressão que afete base. #128 transversal; não tentar toda paridade de providers. #132/#133/#134 só depois do caminho crítico, se houver capacidade e sem duplicar SDK.
- C4 #47/#48/#126: revisão do guia e acessibilidade; medir baseline de cold start/latência, memória e tamanho com metodologia reproduzível, sem inventar benchmark. E2E integrado, teste de race, build cross-platform e regressões dos outros lanes.
- C5 #41/#39/#40/#55/#62: preparar Windows somente após gate Web, ou validar recortes locais já disponíveis sem declarar aceite. Assinatura, keyrings reais e macOS dependem de ambiente/credenciais autorizados. Não atrasar v0.2 por matriz de releases ou ativar publicação. #64/#67/#71, billing, ADE e canais são ondas posteriores.
- Ownership: internal/gateway, internal/harness, internal/providers, IAPro-SDK, scripts, CI, E2E e qualidade. B é dono de testes de componentes; A é dono de testes de persistência. C revisa testes cruzados, não modifica mesmos arquivos simultaneamente.

## 2 — Contratos e integração serial

Orquestrador publica tabela de ownership por caminho, issue, dependências, SHA base e estado. Antes de alterar api/openapi.yaml, package.json/lock, go.mod/go.sum, tokens, i18n, migrations ou CI, adquirir lock lógico do coordenador; único escritor; outros enviam requisitos e patches. Gerar TS/Dart/i18n/tokens pelos scripts da base, não editar saída manual. Sem reescrever migrações existentes. A define interface de resultados e autorização, C valida fronteiras de provider, B usa contratos tipados; se backend pendente, B usa fixture explícita somente em testes.

Ordem sugerida de cherry-pick/reconciliação: contrato de segurança/SDK e migrations A/C → serviços e testes A → shell/design B → conversa B → rotinas/aprovação B → E2E/quality C. Alterações independentes podem entrar antes. Após cada lote, atualizar worktrees de quem depende, resolver conflitos semanticamente, revisar diff e rodar testes afetados. Nenhuma branch remota adicional sem necessidade justificada. Se HEAD remoto mudar, fetch, comparar snapshots, integrar deltas sem apagar trabalho alheio; evitar force push. PR consolidado para develop, Refs #N, sem Closes em critérios parciais.

## 3 — Ciclo de execução (8h sugeridas; ajustar ao tempo disponível)

| Janela relativa | A | B | C | Coordenador |
|---|---|---|---|---|
| 0–30min | auditoria MCP/receipts | catálogo/kit | baseline CI/SDK | preflight e ownership |
| 30min–3h | #57 persistência e #54 | #175 + #204 isolado | #53/#117 + contrato #113 | primeiro lote, testes |
| 3–5h | #113 + #56/#61/#63 | #205 | custos/cancelamento/integração SDK | consolidar contratos, E2E parcial |
| 5–7h | #31 integração e bugs | #206 e E2E | #193/#120, E2E e regressões | candidato único, CI |
| última hora | corrigir bloqueios reais | corrigir fluxo/UX | auditoria cruzada e CI | congelar escopo, registrar evidências |

Em cada ciclo: pegar próxima issue Ready da própria fila; ler critérios e código; implementar recorte completo; executar testes; revisar diff; commit pequeno; entregar ao coordenador com evidência. Se travar em autorização, dependência, ambiente ou segredo, registrar bloqueio verificável e pegar próxima tarefa independente. Nunca gastar a noite esperando CI: avançar em worktree limpa enquanto não altera candidato em validação. Se CI falhar, priorizar causa, corrigir e reexecutar; não rebaixar testes. Última hora é hardening, não novas funcionalidades.

## 4 — Definition of Done

Por issue, registrar critério por critério, resultado real, arquivos/commits, comandos e saída relevante, CI do SHA e limitações; status IMPLEMENTADO_LOCAL / CI_VERDE / INTEGRADO / ACEITO / BLOQUEADO, distintos. Não encerrar issue de homologação real por mock ou simples merge. Não substituir status do GitHub Project por labels inventadas. Preservar responsáveis humanos; alterações de atribuição/escopo somente autorizadas. Fechar duplicatas só após prova de equivalência.

Comandos da base (Go 1.25, Node >=22.12):
```bash
npm ci
npm run format
npm run format:check
npm run lint
npm run contracts:check
npm run quality
go test ./... -count=1
go test -race ./... -count=1
npm run test:renderer -w apps/desktop
npm run desktop:e2e
git diff --check
```
Executar E2E Web/build/test scripts novos e integrá-los ao quality/CI, com ambiente descartável. Testes nativos pelos workflows oficiais. Se comandos não disponíveis, registrar erro e não fingir execução. Não ocultar skip, flaky, race, warning ou alteração de lockfile não explicada. Revisão cruzada: A revisa autorização do Web, B revisa UX e estados do core, C revisa persistência e contratos; orquestrador resolve achados. Revisão de IA não equivale à humana.

## 5 — Gates e entrega ao final

G0: #31 demonstra API/CLI: conversa autorizada, rotina diária, resultado após restart, aprovação externa/negação e efeito único, auditoria e custo. #175 catálogo com testes e evidência visual. G1: #204→#205→#206 completos, #188 E2E, credenciais/isolamento/CSRF/revogação e reconexão. Piloto real de 7 dias é posterior e exige aceite humano. G2: #41 Windows após G1; mobile #71 após Windows. Não avançar distribuição antes dos gates.
 
Ao final, entregar SHA base e candidato, PR e CI, tabela de issues com estado real, critérios restantes, riscos, testes/screenshot, ordem de integração SDK→Calango, e roteiro de homologação manual mínimo. Se gates incompletos, resultado NO-GO com passos objetivos; se candidato técnico passou, GO_TECNICO para revisão, não release automática. Só declarar GO de piloto após aceite autorizado e evidências reais. Não alterar main, tags, release, deploy público, rulesets ou credenciais. Após merge autorizado, verificar hashes/CI pós-merge, fechar PRs absorvidos e remover apenas branches comprovadamente redundantes, sem excluir main/develop ou trabalho ativo. 

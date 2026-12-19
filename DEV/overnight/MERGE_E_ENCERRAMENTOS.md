# Promoção e elegibilidade de encerramento

Validação iniciada em 19/12/2026 UTC, após solicitação explícita de merge nos dois projetos e de análise do que pode ser fechado. Posteriormente, o mantenedor delegou a decisão e a execução dos encerramentos comprovados. Isso não autoriza simular aceite humano, publicar release ou contornar proteção.

## Estado comprovado da promoção

- **IAPro-SDK:** PR [#43](https://github.com/IAPro-Community/IAPro-SDK/pull/43) merged em `main`, commit `e70a3f4f471419e09950404458aa4053cfbffdf8`. A árvore é idêntica ao candidato `d5fa437`. CI do PR e CodeQL passaram antes do merge; [CI da main](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50429409722) passou depois. Vet e test-race Go1.26 completos também passaram numa worktree isolada do commit de merge.
- **Calango:** #320 integrado na develop `5fb7348bd154a141de02b80dabaaae2a7b4ace99`, com gates e31/31 E2Es aprovados. Promoção #321 aberta; última consulta exige revisão humana independente, ainda ausente. Main exige merge commit, gates estritos e aprovação após o último push. Essa aprovação não pode ser substituída por análise de IA, autorização genérica ou acesso admin.
- A develop avançou para `0c29185` pelo PR #294 e depois para `0a11399` pelo PR #319, ambos integrados pelo mantenedor. A reconciliação preserva a carga realmente instalada, o workflow oficial linux-reinstall e a auditoria completa server/discover/initialize/tools/list da fixture MCP, sem sobrepor trabalho recente.
- Os artefatos homologáveis anteriores continuam identificados por `29446d2` em [RESULTADO.md](RESULTADO.md). Não foram renomeados como se tivessem sido compilados de um SHA posterior. O bloqueio de sandbox AppImage e os limites de hardware/keyring/provider real continuam válidos.

Os PRs [Calango #294](https://github.com/IAPro-Community/calango/pull/294) e [#319](https://github.com/IAPro-Community/calango/pull/319) já estão fechados por merge real do mantenedor. Não são novos candidatos a encerramento nem fecham #285/#289: contêiner e E2E não equivalem a aceite em Pop!_OS.

## Regra de decisão

1. **PR absorvido:** pode ser encerrado como substituído quando seu delta funcional estiver efetivamente na base de destino e houver evidência da integração. Não afirmar que o PR original foi merged se houve cherry-pick/port em outro PR. Preservar branch, autoria e links.
2. **PR alternativo/experimento:** pode ser encerrado como não escolhido ou experimento concluído, com motivo explícito. Não marcá-lo como implementação entregue nem fechar a issue vinculada por isso.
3. **Issue:** só encerrar quando todos os critérios próprios e o aceite exigido estiverem comprovados. Teste verde, captura, patch equivalente ou merge de um PR de recorte não substituem os critérios restantes.
4. Não usar `Closes` em epics ou critérios parciais. Não autoaprovar PRs, atestar CLA em nome de alguém, excluir branches originais nem alterar rulesets.

## PRs do SDK

| PR | Elegibilidade | Evidência e ressalva |
|---|---|---|
| #32 | **Encerrado como absorvido por #43** | Catálogo source-aware integrado em524667f e presente na main e70a3f4; testes de identidade/fonte/TTL/visibilidade e matriz passaram. Não fecha #13/#15/#16 nem prova catálogo de conta real. |
| #33 | **Encerrado como absorvido por #43** | Runtime experimental1ab3dc7/b444001 presente na main; parser/subprocesso/cancelamento/verificador terminal testados. Conformance real, resume, isolamento/configuração do servidor e ativação no consumidor não foram aceitos. |
| #41 | **Encerrado como absorvido por #43** | Correção argv3797c89/7dda228 presente na main, com regressões e race. Preserva argumentos após `--`; não amplia #40 nem troca pin por si só. |
| #34 | **Manter aberto/bloqueado**, não fundir | Gate #36 e paridade Nexus não satisfeitos; stack remoto não foi absorvida nem ativada. |
| #35 | **Manter aberto/bloqueado**, não fundir | Depende de #24/#36 e transporte aprovado. UI compartilhada não é prova de integração dos consumidores. |
| #37 | **Manter aberto** | O próprio documento declara amostra incompleta. Não é auditoria integral de paridade e não autoriza fechar #36. |

O encerramento por substituição dos três primeiros PRs não registra uma revisão humana inexistente do PR original; registra onde o código efetivamente entrou. Nenhum deles contém autorização para fechar automaticamente as issues amplas referenciadas.

## PRs do Calango

O #320 absorveu os recortes abaixo na develop `5fb7348`. Antes dos encerramentos, os15 heads elegíveis Calango/SDK foram comparados ao snapshot anteriormente analisado: nenhum havia mudado. Não houve merge dos heads originais, exclusão de branches ou encerramento automático de epics.

| PRs | Destino possível | Critério para encerrar e o que não significa |
|---|---|---|
| #269, #270 | Absorvidos pela integração | TLS/isolamento e revogação de socket foram portados e testados com race e conexão real. Após absorção na develop, podem fechar como substituídos; #204/#188 continuam com critérios próprios. |
| #277 | Absorvido pela integração, recorte explícito | Opt-in Web/TLS incorporado; sintaxe e compose conferidos. Não afirmar que instalador root, DNS/certificado público ou deploy externo foram homologados localmente. |
| #282 | Absorvido pela integração | Foco compartilhado e contraste testados; não fecha aceite Figma #175 nem auditoria multiplataforma #48. |
| #306 | Absorvido pela integração | Provas API/scheduler/restart sem reenvio passaram. Não encerra #206/piloto humano e não comprova provider real. |
| #307, #308 | Absorvidos pela integração | Guias e aviso Maestro nos três idiomas integrados; comandos locais e i18n verificados. #47 ainda exige aceite do guia; #59 não recebeu migração de logins. |
| #309 | Absorvido pela integração | Três testes de alto contraste/zoom/controle negativo passaram nas11 telas. Não substituem leitor de tela ou Windows físico e não fecham #48. |
| #313 | Absorvido pela integração | Port escolhido do journal pré-dispatch, migração0019 e regressões/race/smoke passaram. Não prova reconciliação pública, provider real nem fecha #31/#60/#113. |
| #262 | Substituído pelo recorte #313 | Não fundir a stack antiga na base alternativa. Encerrar apenas como substituído, citando o port e sua integração efetiva; não afirmar merge do head original. |
| #252, #275 | Pins alternativos superados | O consumidor usa b444001 externamente verificável, com matriz e consumidor aprovados. Podem ser encerrados como não escolhidos/substituídos após integração do pin; não integrar dois manifests concorrentes. |
| #319 | **Já merged na develop0a11399** | Merge concorrente do mantenedor foi incorporado preservando a auditoria server/discover/initialize/tools/list e a recusa de tools/call. Não fechar novamente nem contar como encerramento desta automação; #289 continua exigindo Pop!_OS. |
| #274 | Registro histórico, não entrega nova | Atualiza achado D14 anterior. Se retirado, encerrar como registro superado após decisão do mantenedor; não transformar medição antiga em nova evidência nem fechar #48. |
| #300, #301 | Diagnósticos não escolhidos para integração | Foram considerados na investigação. Provas frias atuais e métricas próprias existem; podem ser encerrados como experimentos concluídos/não integrados, preservando resultados e branches. |
| #302, #304, #316, #317 | **Não integrar** | Títulos declaram experimento/rascunho não integrável. Elegíveis a encerramento administrativo por descarte do experimento, nunca como feature entregue ou aceite AT-SPI. |
| #283 | **Manter aberto** no fluxo Windows | Gate de pacote instalado Windows não foi integrado nem validado por esta rodada Linux. |
| #295, #296, #311 | **Manter como propostas** | ADE-deploy, mídia e senha admin VPS exigem decisões/contratos próprios. Uma proposta documental não é implementação ou autorização externa. |
| #310 | **Manter aberto/fora do candidato** | Workflow de release/chave de licença não autorizado nesta missão. Nenhuma tag ou release foi publicada. |

### Encerramentos efetivamente executados

- **Nesta execução, absorção/substituição:** SDK #32/#33/#41; Calango #269/#270/#277/#282/#306/#313/#262/#252/#275 —12 PRs, com comentário individual e branch preservada.
- **Já encerrados ao efetuar a operação:** Calango #307/#308/#309. Não foram encerrados novamente nem contados entre os12.
- **Arquivamento administrativo, sem merge:** Calango #300/#301/#302/#304/#316/#317/#322/#323/#324 —9 PRs. Não representam novas funcionalidades nem aceites físicos.
- #274 continua como registro histórico: não foi arquivado sem decisão específica sobre preservação desse registro.

### Diagnósticos Linux consolidados

| PR arquivado | Resultado observado | Limite da evidência |
|---|---|---|
| #322 | [Job50443947242](https://github.com/IAPro-Community/calango/actions/runs/50443947242/job/155646518248): PASS nominal de create/reload/delete no Secret Service descartável Ubuntu24.04. | Não é sessão pessoal, pacote instalado ou aceite físico Pop!_OS. |
| #323 | [Job50444383020](https://github.com/IAPro-Community/calango/actions/runs/50444383020/job/155647919816): PASS na recuperação do token do daemon empacotado e dos metadados do marcador após reinício. | Não prova decriptação do valor do marcador, reinício da sessão gráfica ou aceite físico Pop!_OS. |
| #324 | [Job50499204489](https://github.com/IAPro-Community/calango/actions/runs/50499204489/job/155818562770): FUSE disponível, user namespace indisponível, exit78. | AppImage não executada; runner inelegível, não regressão do Calango. Sem alteração de política ou desativação do sandbox. |

O #325 é independente: seu smoke NSIS de reinstalação da mesma versão passou; o CI geral inicialmente falhou no carregamento do Electron, com `markResourceTiming`/Undici e `ERR_UNEXPECTED`. A reexecução do [CI50511587132](https://github.com/IAPro-Community/calango/actions/runs/50511587132) passou sem alterar código, testes ou timeout, mas o [CI do head sincronizado](https://github.com/IAPro-Community/calango/actions/runs/50539734398/job/155944611289) reproduziu a mesma falha,30/31 aprovados. Não integrar enquanto o gate estiver vermelho. Não transformar reinstalação da mesma versão em prova de upgrade, assinatura ou aceite físico Windows.

### Bootstrap #327: correção da ordem de inicialização

- Prova original preservada: [job155856859420](https://github.com/IAPro-Community/calango/actions/runs/50511587132/job/155856859420), artefato `desktop-e2e-falhas`17318679726. Janela branca, `app://calango/` falha antes de Agents; erro interno Undici ao acessar `performance.markResourceTiming`.
- No runtime exato Electron45.4.1/Node24.22.3/Undici7.30.2, `protocol.handle` constrói Headers no callback nativo antes do handler; a inicialização lazy do Undici lê esse global. Isso localiza a fronteira, mas não prova por que o global ficou indefinido naquele processo.
- Baseline isolada, sem patch:20 boots frios do onboarding passaram em73.53s; o cenário original isolado passou em6.31s.
- Suíte completa com `--retries=0 --repeat-each=3 --max-failures=1`:66 testes passaram,1 falhou e26 não executaram em762.21s. As duas primeiras repetições31/31 passaram; a terceira falhou no catálogo por `ERR_CONNECTION_REFUSED` do servidor Vite, não pelo erro Undici. Não apresentar essa execução como93/93 verde nem como reprodução da causa original.
- Uma primeira tentativa local sem `web:build` produziu timeout distinto e não foi usada como prova do Undici. O build Web e Desktop completos foram refeitos pelo executor preparado antes das evidências acima.
- Após a segunda reprodução em CI, o bootstrap passou a capturar o construtor real `Response` no contexto principal antes do registro do protocolo e a usá-lo nos quatro caminhos do handler. Isso remove a inicialização lazy de Undici do primeiro callback nativo, sem mutação de globais, polyfill, exceção adicional, retry, aumento de timeout ou alteração de sandbox/CSP. A causa interna de o global estar indefinido no processo original não é atestada como diagnóstico completo do Electron.
- Com a mudança: suíte original31/31 passou em353.90s; onboarding e nova regressão do protocolo passaram40/40 em106.56s, sempre sem retries. A regressão percorre o protocolo nativo real: HTML200 com CSP, arquivo ausente/host inválido404 e caminho fora da raiz403. Não é mock do handler nem uma segunda cópia do teste de onboarding.
- O CI do commit efetivamente publicado e a decisão de integração são registrados no PR #328. Não reutilizar o verde anterior do PR documental como prova da mudança de runtime. O aceite técnico da correção não substitui homologação física Linux.

## Issues: o que pode ser considerado para aceite

A classificação individual dos116 itens de issue permanece em [STATUS.md](STATUS.md). A análise de PR acima não converte os estados `diagnóstico` ou `equivalente comprovado` em aceite integral de issue.

| Issue | Resultado da validação de fechamento |
|---|---|
| SDK #17 | **Encerrada por aceite técnico delegado:** Go1.25 tratado como baseline de compatibilidade, mantendo mínimo Go1.23 exigido pelo contrato do SDK. Vet e test-race da main e70a3f4 foram novamente executados com Go1.25.14:30 pacotes aprovados,1 sem testes,51.44s incluindo download. Sem dependência MCP adicionada sem uso; Calango #193 já aceito. |
| Calango #255 | **Já encerrada pelo mantenedor:** issue registra develop5fb7348, job E2E31/31 em4,5min, guards negativos e verificação do display no processo principal. Não foi reaberta nem contada como encerramento desta execução. Capturas não substituem aceite visual humano. |
| Calango #47 | **Não fechar ainda:** comandos/guias foram corrigidos; o esclarecimento Codex/Anthropic do #326 foi integrado na developf6e4846 com gates aprovados. Isso não substitui a revisão humana do guia exigida pela issue. |
| Calango #289 | **Não fechar:** checklist exige Pop!_OS com conector controlado; Ubuntu/Debian/Xvfb não atendem esse item. #319 é apenas prova automatizada do recorte. |
| Calango #285, #40, #62, #63 | **Não fechar:** hardware/sessão/keyring/instalação física e, conforme o item, outra plataforma ou restore entre esquemas distintos não comprovados. AppImage possui bloqueio real, não teste dispensado. |
| Calango #48, #175 | **Não fechar:** Figma, leitor de tela e plataformas reais continuam sem aceite; alto contraste emulado não substitui esses critérios. |
| Calango #53, #54, #56, #57, #59, #60, #61, #113, #121, #127, #201 | **Não fechar por este merge:** provider/conta real, ação externa autorizada, memória, auditoria completa ou conformance ainda têm critérios próprios não satisfeitos integralmente. |
| Calango #187, #188, #204, #205, #206 | **Não fechar:** jornadas técnicas e recortes Web passaram, mas nó/piloto/provider real e aceite humano não são equivalentes às fixtures. #188 exige cinco pessoas/sete dias. |
| Calango #128 e SDK #1–#6/#13–#16/#20/#24/#36 | **Não fechar:** merge e pin não provam extração/paridade/Nexus, provenance jurídica, lifecycle/probes reais, toda a UI compartilhada ou Remote Connect. |
| Demais issues classificadas | **Manter abertas conforme seus critérios:** fases futuras, outra plataforma, decisão de produto, jurídico, orçamento, consentimento ou deploy não autorizados não viram “resolvidos” por housekeeping. Board #207, OAuth #122 e atualização automática #125 não estão entregues. |

Calango #193 foi consultada e já está CLOSED, com aceite anterior registrado pelo mantenedor. Não foi reaberta nem contada como encerramento desta sessão.

## Operação autorizada e trilha de auditoria

Após o levantamento, o mantenedor pediu decisão e implementação autônomas. Foram executados os encerramentos individualizados acima e o aceite técnico SDK #17; sem edição de checklist para fingir aceite, comentário atribuído a humano ou exclusão de branches. PR merged por operação real continua diferente de PR encerrado como substituído ou diagnóstico arquivado.

As evidências finais da promoção, números dos PRs de integração/promoção, SHAs e eventuais bloqueios são registrados nos próprios PRs e no checkpoint local `.overnight/checkpoint.md`, sem alterar retroativamente os resultados e os checksums de [RESULTADO.md](RESULTADO.md).

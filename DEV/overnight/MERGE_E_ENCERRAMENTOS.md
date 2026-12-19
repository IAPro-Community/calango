# Promoção e elegibilidade de encerramento

Validação iniciada em 19/12/2026 UTC, após solicitação explícita de merge nos dois projetos e de análise do que pode ser fechado. Este registro não é autorização para fechamento em massa, aceite humano, publicação de release ou bypass de proteção.

## Estado comprovado da promoção

- **IAPro-SDK:** PR [#43](https://github.com/IAPro-Community/IAPro-SDK/pull/43) merged em `main`, commit `e70a3f4f471419e09950404458aa4053cfbffdf8`. A árvore é idêntica ao candidato `d5fa437`. CI do PR e CodeQL passaram antes do merge; [CI da main](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50429409722) passou depois. Vet e test-race Go1.26 completos também passaram numa worktree isolada do commit de merge.
- **Calango:** promoção deve seguir integração → develop → main. Develop exige PR squash e gates `quality-gate`/`ci-nativa-gate`; main exige PR com merge commit, os mesmos gates estritos e uma aprovação humana independente após o último push. Essa aprovação não pode ser substituída por análise de IA, autorização genérica, acesso admin ou aprovação do próprio PR.
- A develop avançou para `0c29185` por merge humano do PR #294. A reconciliação preserva as verificações novas do daemon/app realmente instalados e o workflow já integrado `linux-reinstall.yml`; não restaura a versão parcial antiga sobre trabalho recente.
- Os artefatos homologáveis anteriores continuam identificados por `29446d2` em [RESULTADO.md](RESULTADO.md). Não foram renomeados como se tivessem sido compilados de um SHA posterior. O bloqueio de sandbox AppImage e os limites de hardware/keyring/provider real continuam válidos.

O PR [Calango #294](https://github.com/IAPro-Community/calango/pull/294) já está fechado por merge real. Isso não fecha #285: reinstalação em contêiner não equivale a aceite em Pop!_OS.

## Regra de decisão

1. **PR absorvido:** pode ser encerrado como substituído quando seu delta funcional estiver efetivamente na base de destino e houver evidência da integração. Não afirmar que o PR original foi merged se houve cherry-pick/port em outro PR. Preservar branch, autoria e links.
2. **PR alternativo/experimento:** pode ser encerrado como não escolhido ou experimento concluído, com motivo explícito. Não marcá-lo como implementação entregue nem fechar a issue vinculada por isso.
3. **Issue:** só encerrar quando todos os critérios próprios e o aceite exigido estiverem comprovados. Teste verde, captura, patch equivalente ou merge de um PR de recorte não substituem os critérios restantes.
4. Não usar `Closes` em epics ou critérios parciais. Não autoaprovar PRs, atestar CLA em nome de alguém, excluir branches originais nem alterar rulesets.

## PRs do SDK

| PR | Elegibilidade | Evidência e ressalva |
|---|---|---|
| #32 | Fechável como **absorvido por #43** | Catálogo source-aware integrado em524667f e presente na main e70a3f4; testes de identidade/fonte/TTL/visibilidade e matriz passaram. Não fecha #13/#15/#16 nem prova catálogo de conta real. |
| #33 | Fechável como **absorvido por #43** | Runtime experimental1ab3dc7/b444001 presente na main; parser/subprocesso/cancelamento/verificador terminal testados. Conformance real, resume, isolamento/configuração do servidor e ativação no consumidor não foram aceitos. |
| #41 | Fechável como **absorvido por #43** | Correção argv3797c89/7dda228 presente na main, com regressões e race. Preserva argumentos após `--`; não amplia #40 nem troca pin por si só. |
| #34 | **Manter aberto/bloqueado**, não fundir | Gate #36 e paridade Nexus não satisfeitos; stack remoto não foi absorvida nem ativada. |
| #35 | **Manter aberto/bloqueado**, não fundir | Depende de #24/#36 e transporte aprovado. UI compartilhada não é prova de integração dos consumidores. |
| #37 | **Manter aberto** | O próprio documento declara amostra incompleta. Não é auditoria integral de paridade e não autoriza fechar #36. |

O encerramento por substituição dos três primeiros PRs não registra uma revisão humana inexistente do PR original; registra onde o código efetivamente entrou. Nenhum deles contém autorização para fechar automaticamente as issues amplas referenciadas.

## PRs do Calango

As condições abaixo distinguem código presente na branch de trabalho de código efetivamente absorvido pela develop. Antes de encerrar como absorvido, conferir o merge do PR de integração e seus gates; não apenas o head `integration/overnight-linux`.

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
| #319 | Recorte funcional absorvido; registrar delta de fixture | Candidato cobre catálogo por clique sem tools/call. Head atual6e3017c incorpora develop e estilo; desde06bc há só formatação no fixture. Nosso71aa6c0 não registra `server/discover` no log, ao contrário do PR original, mas responde -32601 e audita initialize/tools/list. Não alegar identidade de teste/commit; fechar como substituído somente com essa diferença documentada, sem fechar #289 antes do Pop!_OS. |
| #274 | Registro histórico, não entrega nova | Atualiza achado D14 anterior. Se retirado, encerrar como registro superado após decisão do mantenedor; não transformar medição antiga em nova evidência nem fechar #48. |
| #300, #301 | Diagnósticos não escolhidos para integração | Foram considerados na investigação. Provas frias atuais e métricas próprias existem; podem ser encerrados como experimentos concluídos/não integrados, preservando resultados e branches. |
| #302, #304, #316, #317 | **Não integrar** | Títulos declaram experimento/rascunho não integrável. Elegíveis a encerramento administrativo por descarte do experimento, nunca como feature entregue ou aceite AT-SPI. |
| #283 | **Manter aberto** no fluxo Windows | Gate de pacote instalado Windows não foi integrado nem validado por esta rodada Linux. |
| #295, #296, #311 | **Manter como propostas** | ADE-deploy, mídia e senha admin VPS exigem decisões/contratos próprios. Uma proposta documental não é implementação ou autorização externa. |
| #310 | **Manter aberto/fora do candidato** | Workflow de release/chave de licença não autorizado nesta missão. Nenhuma tag ou release foi publicada. |

## Issues: o que pode ser considerado para aceite

A classificação individual dos116 itens de issue permanece em [STATUS.md](STATUS.md). A análise de PR acima não converte os estados `diagnóstico` ou `equivalente comprovado` em aceite integral de issue.

| Issue | Resultado da validação de fechamento |
|---|---|
| SDK #17 | **Candidata técnica a aceite:** CI Go1.25, contratos, publicação de revisão consumível e coordenação com Calango #193 comprovados. O SDK mantém mínimo Go1.23 por contrato e compatibilidade1.25; não declarar alteração de `go.mod` para1.25. Registrar essa distinção no aceite antes de fechar. |
| Calango #255 | **Candidata após gates e aceite:** wrapper Xvfb, ambiente isolado, guards e31/31 sem retries foram exercitados. Registrar no PR os comandos/durações, XDG_RUNTIME_DIR e porta dedicada; aguardar CI do conjunto efetivamente integrado. Não usar somente os antigos greens de #272/#273 ou o falso verde causado por env. |
| Calango #47 | **Não fechar ainda:** comandos/guias foram corrigidos e exercitados, mas a issue exige aceite humano do guia. A correção #308 não substitui esse aceite. |
| Calango #289 | **Não fechar:** checklist exige Pop!_OS com conector controlado; Ubuntu/Debian/Xvfb não atendem esse item. #319 é apenas prova automatizada do recorte. |
| Calango #285, #40, #62, #63 | **Não fechar:** hardware/sessão/keyring/instalação física e, conforme o item, outra plataforma ou restore entre esquemas distintos não comprovados. AppImage possui bloqueio real, não teste dispensado. |
| Calango #48, #175 | **Não fechar:** Figma, leitor de tela e plataformas reais continuam sem aceite; alto contraste emulado não substitui esses critérios. |
| Calango #53, #54, #56, #57, #59, #60, #61, #113, #121, #127, #201 | **Não fechar por este merge:** provider/conta real, ação externa autorizada, memória, auditoria completa ou conformance ainda têm critérios próprios não satisfeitos integralmente. |
| Calango #187, #188, #204, #205, #206 | **Não fechar:** jornadas técnicas e recortes Web passaram, mas nó/piloto/provider real e aceite humano não são equivalentes às fixtures. #188 exige cinco pessoas/sete dias. |
| Calango #128 e SDK #1–#6/#13–#16/#20/#24/#36 | **Não fechar:** merge e pin não provam extração/paridade/Nexus, provenance jurídica, lifecycle/probes reais, toda a UI compartilhada ou Remote Connect. |
| Demais issues classificadas | **Manter abertas conforme seus critérios:** fases futuras, outra plataforma, decisão de produto, jurídico, orçamento, consentimento ou deploy não autorizados não viram “resolvidos” por housekeeping. Board #207, OAuth #122 e atualização automática #125 não estão entregues. |

Calango #193 foi consultada e já está CLOSED, com aceite anterior registrado pelo mantenedor. Não foi reaberta nem contada como encerramento desta sessão.

## Operação autorizada e trilha de auditoria

O pedido atual foi **validar** o que pode ser fechado. Portanto, não houve fechamento remoto em massa, edição de checklist para fingir aceite, comentário atribuído a humano ou exclusão de branches. PR merged por operação real é diferente de PR que só pode ser encerrado como substituído.

As evidências finais da promoção, números dos PRs de integração/promoção, SHAs e eventuais bloqueios são registrados nos próprios PRs e no checkpoint local `.overnight/checkpoint.md`, sem alterar retroativamente os resultados e os checksums de [RESULTADO.md](RESULTADO.md).

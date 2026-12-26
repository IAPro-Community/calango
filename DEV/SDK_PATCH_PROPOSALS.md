# IAPro-SDK — propostas reconciliadas

## Pin corrente e proveniência

No `go.mod` do Calango em `688b3ded50058fe036ae6d627110fab23222dd2a`, o pin corrente é
`github.com/IAPro-Community/IAPro-SDK v0.0.0-20261220044606-acdcf596f235`.
O commit [acdcf596f235](https://github.com/IAPro-Community/IAPro-SDK/commit/acdcf596f235a07ddd7224ed416873258a20b5cb)
trata do encerramento de jobs Windows. O README nesse pin descreve os
contratos de provedores e custo, não um fluxo de imagem validado. As provas de
resolução externa e CI registradas abaixo referem-se ao pin histórico
`5ba01c737781`; não são revalidação do pin atual.

No recorte histórico abaixo, o Calango consumia `github.com/IAPro-Community/IAPro-SDK v0.0.0-20261220025351-5ba01c737781`, código publicado primeiro na branch `integration/overnight-linux` do SDK, em `5ba01c737781893c62fb7bad732a84ef9c2211e5`. `go get` por SHA, `go list -m -json` e `go mod verify` confirmaram resolução externa em `go/pkg/mod`, com `GOWORK=off` e sem replace. O workspace privado serviu somente ao experimento anterior e foi removido.

- Módulo: `h1:g1AxdpPJW3ytbXql0fDKdlDBSBTIwEkhJFMtNamFdxY=`.
- go.mod: `h1:SLKQqo08JxcQgDi8pcuQdvy+HJWoJ5AI/Cgp6khgutg=`.
- [PR SDK44](https://github.com/IAPro-Community/IAPro-SDK/pull/44): limite de discovery através de invalidação e lifecycle non-turn. Main, tags e releases não foram movidas por esse recorte.

Os pins `7ff06ee54388`, `028ae3a56c48`, `b4440015577f` e `a6edea9f64db` identificam etapas históricas. O snapshot original de01/12/2026 foi escrito durante uma execução em que o SDK era somente lido; isso não descreve o trabalho publicado acima. Não reimplementar propostas já adotadas com base naquele snapshot.

## Estado das propostas

| Proposta | Estado e implementação compartilhada | Fronteira que permanece no host |
|---|---|---|
|1 — descendentes de turno | **Implementada e adotada.** `providers/process.RunWithOptions` com `Options{ProcessGroup:true}`; Codex usa o runner real do SDK. | Binário, flags, HOME, ambiente permitido, workspace, MCP, autorização e quando cancelar. |
|2 — conformidade | **Implementada e adotada.** `providers/conformance`; `internal/conformance` delega tipos, vocabulário e fronteira de fallback ao SDK. | Fixtures de cada adaptador, protocolo efetivamente suportado e interpretação do resultado no produto. |
|3 — contadores cumulativos monotônicos | **Implementada e adotada.** `providers.UsageCounter`; `internal/anthropic/anthropic.go` usa Input/Output/Fill para eventos repetidos e fora de ordem. | Parser SSE, exigência de evento terminal, estimativa de uso faltante, reservas e ledger. Não é necessário criar outro adapter SSE no SDK para compartilhar o contador. |
|4 — comandos non-turn | **Implementada e adotada.** `process.Start`/`Command.Wait`, `CheckLoginStatusWithOptions`, `StartStdioRPCWithOptions` e `DedicatedQuotaConfig.ProcessOptions`. | Factories autorizadas e configuração de conta. Disponibilidade, login de quota e app-server de quota selecionam o mesmo cleanup do SDK; o executor npm/Maestro também usa o lifecycle genérico, sem tornar esse comando um turno de modelo. |
|5 — geração assíncrona de uma imagem | **Proposta, não implementada.** Refinamento de [Calango #286](https://github.com/IAPro-Community/calango/issues/286). | Autorização, orçamento durável, aprovação, isolamento de artefato e retenção; modelo e conta de teste ainda a decidir. |
|6 — login do Codex por chave de API | **Proposta, não implementada.** `CheckLoginStatusWithOptions` só reconhece `logged in`; o Codex 0.180.0 responde `API key configured` e sai com 0. | Mínimo temporário em `internal/harness/codex.go`, removido quando o SDK aceitar a saída 0. |

## Lifecycle e compatibilidade

`process.Start(cmd, opts)` configura/inicia/arma na mesma goroutine. `Command` é retornado por valor, sem mutex/Once copiado: um proprietário e uma chamada a Wait. I/O deve estar configurado antes de Start. `Command.Wait` faz reap e libera os recursos depois de o callback de cancelamento terminar. O RPC mantém pipes, framing, serialização e Close idempotente; não foi substituído por um executor fictício.

O SDK preserva `CheckLoginStatus`, `StartStdioRPC` e `Run` com opções zero para consumidores externos ainda existentes. O Calango seleciona as opções explícitas; não mantém alias local de implementação antiga. Foram removidos `commandWithHome`, `process_group_unix.go`, `process_group_windows.go` e seus testes do helper privado. As provas substitutas exercitam as APIs públicas SDK e os três caminhos reais do host, com descendentes observáveis antes do cancelamento.

Com grupo explicitamente solicitado, a preparação falha fechada se Windows não puder criar/atribuir o job ou se a plataforma não suportar grupos/jobs. Em Windows o CLI é criado suspenso e só retomado depois da atribuição, sem watcher concorrente lendo `cmd.Process`. Erros anteriores à execução podem certificar `ErrNotDispatched`; falha de Wait ou comando previamente iniciado não recebe esse certificado.

Grupos/jobs são mecânica de lifecycle, não sandbox, autorização de ferramentas ou contenção de processo deliberadamente evasivo. Não presumir que um comando curto nunca cria descendentes. Login status e app-server precisam da mesma política explícita.

No Maestro, o daemon cancela e aguarda o scheduler antes de fechar o banco. Isso cobre SIGTERM normal do worker; não promete sobrevivência/cleanup após SIGKILL nem que toda recuperação termine em dois segundos. A recuperação de ativação continua usando seu contexto separado e limitado a dois minutos.

## Discovery de versão — correção adicional da issue13

`runtime/versionprobe.Cache` conta runners realmente ativos, inclusive os de gerações invalidadas. Invalidate limpa resultados/coalescing, mas não libera slots de processos ainda em execução; cancelar waiters também não libera esses slots. O defeito reproduzido admitia o257º runner com256ativos. Regressões cobrem saturação, cancelamento, recuperação dos slots e conclusão antiga sem substituir o resultado novo.

Isso não conclui todos os critérios de lifecycle/discovery da issue13 e não transforma uma versão detectada em prova de login ou capacidade do provider.

## Evidência e limites

- SDK: vet/test completos no Linux com Go1.23 e1.25; vet/race completos Go1.26. Provas reais de subprocessos para login cancelado, Close concorrente, RPC pendente cancelado e distinção pré/pós-despacho.
- Primeiro CI de `f80482b` falhou nas novas provas Windows: a fixture comparava um errno POSIX sintético do Go com Winsock10061. Corrigido somente o reconhecimento nativo, mantendo conexão recusada, prontidão, prazos e asserts. Nenhuma alteração de runtime ou skip para aprovar.
- CI exata de `5ba01c7`: [push50572718039](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572718039), [PR50572720792](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572720792) e [análise50572717986](https://github.com/IAPro-Community/IAPro-SDK/actions/runs/50572717986), todas SUCCESS. Windows/macOS executaram vet/test; race Windows foi skipped pela condição preexistente do workflow, não é uma prova de race Windows.
- Smoke fora da suíte SDK usou printf real, RPC stdio local sintético e shell exit7; HOME isolado, sem credenciais. Não é login ou quota real.
- Smoke do daemon e cliente TS reais atravessou24 checkpoints: criação/replay, vínculo antes do dispatch, execução pelo SDK, filho real cancelado, retry explícito, restart sem redispatch, CAS concorrente, tombstone e histórico privado. CLI e metadata npm eram fixtures privadas, não mocks de produção; perfis e executáveis sintéticos foram removidos.
- Shutdown Maestro: daemon real com npm view sintético e filho sleep real saiu0 em SIGTERM, mas deixava o filho vivo antes da correção. Regressão permanente e o mesmo smoke depois comprovam término do filho. Ambiente, stdout, erro sanitizado e recuperação existente continuam testados.
- Revisão arquitetural independente aprovou SDK/lifecycle/cutover por inspeção e leitura das evidências; não equivale a revisão humana ou jurídica.

Nada disso certifica provider real, autorização para usar conta pessoal, paridade integral Nexus36, Remote Connect, piloto humano, release ou instaladores antigos. Não transportar política de produto, credenciais ou execução paga para o SDK.

## Proposta 5 — uma imagem PNG com limite de gasto e retomada

**Estado: refinamento, não implementada.** A primeira prova é uma imagem para
um único projeto. Não inclui vídeo, lote, fallback entre contas ou publicação.
O pin corrente de `go.mod`, `acdcf596f235`, descreve um [contrato
compartilhado de provedores e custos](https://github.com/IAPro-Community/IAPro-SDK/blob/acdcf596f235a07ddd7224ed416873258a20b5cb/README.md),
mas não estabelece um adapter de imagem nem sua homologação. Não converter imagem em
tokens fictícios para reutilizar `internal/gateway.Request.MaxOutputTokens`.

**Fronteira proposta.** O SDK padroniza a consulta de capacidade por
conta/modelo, a cotação com moeda e validade, submissão de uma unidade, consulta
do estado e obtenção do resultado. O adaptador declara separadamente se admite
chave idempotente, consulta por chave após perda da resposta e cancelamento.
O host autentica o titular, vincula agente e projeto, aplica aprovação e
orçamento, mantém as credenciais no cofre e persiste intenção, recibo,
reserva e arquivo. O SDK não recebe o banco do host; o cliente não recebe
credenciais do provedor. Nenhuma chamada de rede para testar o contrato inicial.

| Etapa | Regra do host e evidência necessária |
|---|---|
| Preparar | Exigir titular/projeto autorizados, modelo com saída PNG, quantidade 1 e dimensão admitida. Criar intenção única por titular, projeto e chave do cliente. Repetição do mesmo pedido devolve a mesma intenção; parâmetros diferentes com a mesma chave são conflito. |
| Confirmar | Mostrar conta/modelo, finalidade, dimensão, moeda e teto no pedido de aprovação. Vincular cotação, validade, limite e parâmetros à mesma fotografia imutável da ação. Recusar cotação sem teto verificável. Negativa ou expiração antes do despacho nunca invoca o provedor. |
| Reservar e despachar | No host, conferir autorização e orçamento disponíveis na admissão; reservar o teto em unidades inteiras e gravar a tentativa antes da chamada. Decisões concorrentes não podem autorizar a mesma verba duas vezes. |
| Recuperar | Se o processo cair depois do possível envio, reconciliar pelo mesmo identificador. Sem prova de não admissão ou idempotência válida no provedor, preservar reserva e marcar `outcome_unknown`, sem reenviar nem trocar conta. Cancelamento solicitado não é estorno. |
| Guardar e liquidar | Validar formato por decodificação limitada, dimensão, tamanho em bytes e SHA-256. Gravar sob ID opaco privado; só liberar referência após persistência do conteúdo. Uma falha de gravação deve retomar a mesma saída, nunca gerar novamente. Liquidar uma só vez por recibo; valor final não comprovado é desconhecido, não zero. |

**Primeiro teste de contrato (fake determinístico, sem rede).** Usar dois
titulares, dois projetos e uma única conta de teste. Fixar cotação de 100
micro-USD, orçamento 150 e PNG pequeno conhecido. Dois pedidos diferentes e
concorrentes não reservam 200; a repetição de um pedido admitido retorna o
mesmo job. Uma decisão negativa faz zero submissões. Injetar queda antes do
envio, após aceitação sem resposta e após gravação dos bytes antes do commit.
Em cada retomada verificar estado, número de submissões, reservas, recibos e
digest baixado. Com consulta por chave: reconciliar e liquidar uma vez; sem
consulta nem idempotência: não reenviar, não liberar a reserva e permitir
conciliação explícita. Negar acesso entre titulares e entre projetos mesmo com
o ID correto; recusar saída inválida ou acima do limite, sem registrar prompt,
segredo ou URL temporária.

**Ordem para habilitar.** Rever esta fronteira com os mantenedores do SDK e
definir responsável; implementar primeiro o contrato e sua conformidade no
SDK e adotar um pin testado. Antes de expor a ação, comprovar isolamento de
projeto (#82), aprovação e recibos (#54, #57), custo e teto (#53, #60) e
armazenamento, autorização, compartilhamento e retenção do arquivo (#107).
O encerramento de #54 não demonstra aprovação nem recibo de mídia. A #107 é
P3, pós-V1: este refinamento não antecipa a fase nem altera o escopo do MVP.
É necessária decisão explícita dos mantenedores sobre o recorte de artefatos
antes de expor a ação. A integração do host precisa demonstrar o fluxo pelo
Desktop (solicitar, aprovar, reiniciar e reabrir a imagem). A homologação real
é separada: modelo, conta de teste e limite aprovados, uma imagem, recibo e
artefato verificados. Esta proposta não cria API, não habilita cobrança e não
constitui aceite da #286.

**Decisões ainda abertas:** mantenedores do SDK e do host devem acordar a
fronteira e o responsável, recorte de artefato e retenção após V1, contrato de
cotação e reconciliação para resultados desconhecidos; a escolha do modelo,
conta de teste e teto de gasto são decisões de homologação, não deste texto.
Não autoriza implementar SDK ou host, chamar um provedor ou antecipar release.

## Proposta 6 — login do Codex por chave de API

Conferido com o Codex CLI 0.180.0, sem conta real:

| Situação | Saída de `codex login status` | Código |
|---|---|---|
| sem login | `Not logged in` | 1 |
| chave de API | `API key configured - …` | 0 |
| `auth.json` ilegível | `Error checking login status: …` | 1 |

`CheckLoginStatusWithOptions` procura `logged in` no texto e devolve `ErrProcess` para a chave de API, embora haja login. Proposta: tratar código 0 sem `not logged in` nem `logged out` como conectado. O texto muda entre versões; o código é o contrato.

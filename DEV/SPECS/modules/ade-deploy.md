# Publicar um projeto do ADE: plano para homologação

**Proposta para #287, em refinamento. Este documento não cria rota, permissão, executor ou publicação e não constitui decisão arquitetural aprovada.** O [instalador do nó](../../DEPLOYMENT.md) hospeda o próprio Calango. Aqui o objeto da aprovação é outro: uma release de um projeto do usuário em um destino de teste.

## Fundação existente e o que falta antes de habilitar um executor

Na develop `688b3ded`, o [contrato de API](../../../api/openapi.yaml) já inclui `/v1/ade/projects` para cadastrar diretórios de repositório autorizados e `/v1/ade/worktrees` para vincular worktrees a projetos e tarefas. O [handler ADE](../../../internal/api/ade.go) encaminha a identidade do proprietário ao serviço e aplica escopos de leitura/escrita. São operações locais do ADE, não autorização de deploy: elas não provam revisão de commit, integridade de artefato, identidade de destino de homologação nem saúde de uma release remota. A fundação Git compartilhada continua sendo consumida do IAPro-SDK, sem duplicar operações Git/worktree no futuro executor.

As dependências abaixo permanecem abertas, ainda que tenham recortes implementados. Não converter a existência de rotas ou a integração de um PR em aceite de implantação.

| Dependência | Condição para prosseguir |
| --- | --- |
| #82 e #83 | Reutilizar cadastro autorizado de projeto e vínculo de tarefa/worktree existentes. Revalidar proprietário, projeto, repositório e tarefa no servidor na preparação e no despacho. A [fundação do ADE](ade.md), um diretório de PTY ou nome de branch não comprovam a revisão de uma release. |
| #86 | Obter, de fonte confiável, a revisão e o CI do commit exato, além da identidade e integridade do artefato produzido. Não aceitar esta prova como texto do agente. |
| #72 e #74 | Comprovar a infraestrutura e execução híbrida aplicáveis; definir o cadastro de destino de homologação vinculado ao projeto, verificar sua identidade e referenciar uma credencial com escopo mínimo sem devolvê-la ao agente. O instalador do nó Calango não é o executor de deploy de projetos. |
| #90 | Demonstrar em dois projetos que um não consegue ler, aprovar, executar nem reverter uma release do outro. |

## Decisões pendentes dos mantenedores

Antes de implementar ou habilitar qualquer adaptador, definir e registrar: modelo de identidade e revisão do destino de teste, referência e escopo/revogação da credencial, capacidades de consulta e reconciliação do adaptador, critérios/limites de saúde, detalhes da política de aprovação (sem dispensar aprovação explícita do plano e do alvo) e condições de rollback (inclusive primeiro deploy sem versão anterior). Nenhum fornecedor, destino, credencial, dispêndio ou ação externa está autorizado por esta proposta. A aprovação de código ou de um plano de teste inerte não autoriza executar deploy nem publicar uma release real.

## Plano que a pessoa aprova

O servidor monta uma versão imutável com: identidade do proprietário, projeto e repositório; commit e digest do artefato; identidade e revisão do destino de teste; release atualmente esperada; efeitos, limites e verificações de saúde; versão anterior e procedimento de restauração. No primeiro deploy, declarar expressamente a ausência de versão anterior e o que será feito em caso de falha. Não inferir autorização para apagar recursos.

A tela mostra o repositório, commit, artefato, destino, mudanças e limite do rollback. A aprovação humana deve apontar para o digest do plano completo e ter prazo. Se destino, artefato, baseline ou rollback mudar, invalidar e apresentar outro plano. Não guardar segredos no plano, nos eventos ou no recibo. O [serviço de aprovações](../../../internal/approvals/service.go) reconhece regras por tipo; a integração precisa garantir que uma regra genérica **não** aprove deploy nem rollback. Não reutilizar aprovação de shell nem oferecer campo de comando livre.

## Recibo e reconciliação

1. Sem aprovação explícita, com negativa, expiração ou mudança no estado esperado: **zero chamadas** ao adaptador. Revalidar titularidade e baseline no servidor antes de despachar.
2. Persistir intenção e chave estável da release antes de qualquer efeito. Duas solicitações concorrentes para o mesmo plano não geram dois despachos; dois planos concorrentes para o mesmo destino não podem promover sobre uma baseline vencida.
3. Se houver confirmação de aplicação, verificar a saúde conforme o plano. Guardar resultado, release anterior, commit, digest, identidade do destino e vínculo com a aprovação. Uma resposta de aceitação do provedor não é prova de saúde.
4. Queda, timeout ou recibo perdido após despacho: marcar estado **incerto**. Consultar pelo identificador da release, sem novo despacho. Se não for possível distinguir aplicado de não aplicado, parar para reconciliação humana.
5. Só reverter ao artefato anterior verificado, no mesmo destino, quando isso estiver explicitamente coberto pelo plano aprovado e o destino ainda estiver na release esperada. Fora disso, pedir aprovação específica. Registrar e verificar a saúde da restauração separadamente. Rollback incerto também não é repetido.

## Primeira prova permitida

Adaptador em memória, relógio controlado, base de teste persistente e dois projetos fictícios. Nada de rede, SSH, DNS, credenciais reais ou execução de processos. Oráculos mínimos:

| Cenário | Resultado observável |
| --- | --- |
| Aprovação válida; artefato e destino conformes | Uma aplicação e um recibo; saúde verificada. |
| Plano negado/expirado, regra genérica, destino de outro projeto ou digest alterado | Nenhuma chamada; nenhum dado do outro projeto exposto. |
| Duas requisições concorrentes ou baseline desatualizada | No máximo uma promoção aceita sobre a mesma baseline. |
| Queda após o efeito, antes do recibo | Reinício consulta a mesma release; sem reaplicação. Sem resposta conclusiva, permanece incerta. |
| Falha de saúde e rollback aprovado | Um rollback para o digest anterior e resultado de saúde registrado; falha não vira sucesso. |
| Primeiro deploy sem versão anterior ou rollback fora do plano | Sem reversão implícita nem exclusão; registrar falha e exigir decisão. |

O teste inerte valida o contrato, não um provedor. O aceite de #287 depende depois de um destino de homologação autorizado, uma release rastreável e evidência de restauração. Não é pré-requisito para testar o pacote Linux.

# Publicar um projeto do ADE: plano para homologação

**Proposta para #287. Nenhuma rota, permissão ou publicação está implementada por este documento.** O [instalador do nó](../../DEPLOYMENT.md) hospeda o próprio Calango. Aqui o objeto da aprovação é outro: uma release de um projeto do usuário em um destino de teste.

## O que falta antes de habilitar um executor

| Dependência | Condição para prosseguir |
| --- | --- |
| #82 e #83 | Resolver proprietário, projeto, repositório e tarefa no servidor. A [fundação de Git](ade.md) observa a sessão; um diretório de PTY ou nome de branch não comprova propriedade nem revisão. |
| #86 | Obter, de fonte confiável, a revisão e o CI do commit exato, além da identidade e integridade do artefato produzido. Não aceitar esta prova como texto do agente. |
| #72 e #74 | Cadastrar o destino de homologação dentro do projeto, verificar sua identidade e referenciar uma credencial com escopo mínimo sem devolvê-la ao agente. |
| #90 | Demonstrar em dois projetos que um não consegue ler, aprovar, executar nem reverter uma release do outro. |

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

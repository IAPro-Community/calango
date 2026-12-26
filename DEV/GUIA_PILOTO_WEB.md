# Guia do piloto Web — Planejar meu dia

Este guia tem duas partes. A **Parte 1** é para quem participa do piloto e não tem perfil técnico. A **Parte 2** é para a equipe que conduz o piloto. Ele cobre só o que o Web faz hoje. O que ainda não existe aparece em "Fora do piloto" ao final de cada parte.

Este guia não registra aceite de gate nem homologação. O estado real das pendências está em [WEB_PILOTO.md](WEB_PILOTO.md) (seção 6) e no gate [#188](https://github.com/IAPro-Community/calango/issues/188). O contexto da entrega é a issue [#47](https://github.com/IAPro-Community/calango/issues/47).

---

## Parte 1 — Para quem participa

### O que você vai fazer

O Calango é um assistente que roda em um ambiente preparado pela equipe só para você. No piloto, você usa o navegador para pedir um **plano do dia**: uma lista de prioridades e próximos passos a partir das pendências que você informar. O plano pode ser gerado na hora ou em um horário que você escolher, todo dia.

Você não precisa instalar nada nem mexer em configurações. A equipe cuida da parte técnica e do modelo de IA usado.

### 1. Entrar

1. Abra no navegador o **link individual** que a equipe enviou. Ele é só seu: não compartilhe.
2. Na tela "Entrar no Calango", escreva o **código de pareamento** no campo "Código de emparelhamento". São oito caracteres, sem espaços, e maiúsculas e minúsculas não importam.
3. Se quiser, dê um nome ao navegador no campo "Nome deste navegador" (por exemplo, "Notebook de casa"). Se deixar vazio, o nome será "Navegador".
4. Clique em "Entrar".

Sobre o código:

- Ele vale **cinco minutos** e só funciona **uma vez**.
- Se aparecer "Código inválido, já usado ou expirado. Gere outro no desktop.", peça um novo código à equipe.
- Se aparecer "Muitas tentativas. Aguarde um minuto e tente de novo.", espere um minuto antes de tentar de novo.

Você nunca vai digitar senha nem chave de acesso. Só o código de pareamento.

### 2. Conhecer a tela

No alto da tela há o nome do Calango, o botão "Sair" e a escolha de tema (escuro, claro ou o do seu sistema) e de idioma. No menu principal há três telas: "Hoje", "Conversas" e "Aprovações". Ao lado de "Aprovações" aparece quantas decisões estão pendentes.

Se você usar teclado, existe o atalho "Ir para o conteúdo" logo no começo da página.

### 3. Tela "Hoje": seu plano do dia

Esta é a tela principal do piloto.

**Criar a rotina "Planejar meu dia"**

1. Em "Criar a rotina do dia", escolha o **agente**. O agente já foi preparado pela equipe.
2. Em "Horário diário", escolha a hora em que o plano deve ser gerado. O horário vale no **fuso do nó**, que aparece no topo da tela ("Fuso do nó"). Ele pode ser diferente do fuso do seu computador, então confira.
3. O campo de pedido já vem com um texto: "Revise minhas pendências e proponha um plano para hoje, em passos curtos." Você pode trocá-lo. Esse é o texto enviado ao agente em cada execução.
4. Clique em "Criar rotina".

Se aparecer "Nenhum agente configurado", avise a equipe. Você não consegue criar o agente pelo navegador.

**Gerar um plano agora**

- Clique em "Executar agora". Aparece a mensagem "Execução enfileirada. O plano aparece no histórico quando terminar."
- Quando terminar, o texto aparece em "Último plano". Antes da primeira execução, você vê "Ainda não há plano. Execute agora para ver o primeiro."

**Pausar e retomar**

- O botão "Pausar" suspende a execução diária. O estado muda de "Ativa" para "Pausada".
- Clique em "Retomar" para voltar ao normal. Você pode usar "Executar agora" a qualquer momento.

**Histórico**

Em "Histórico" ficam as execuções, cada uma com o estado: "pendente", "em execução", "concluída" ou "falhou". Quando falha, a tela mostra o motivo, por exemplo "Orçamento do agente esgotado", "Falha do provedor" ou "Execução interrompida". Se falhar, confira o motivo antes de repetir. Em caso de execução interrompida, erro de armazenamento, resultado incerto ou ação externa, avise a equipe antes de tentar novamente; uma ação pode já ter ocorrido.

**Custo**

Cada plano gasta um pouco do modelo de IA. A tela mostra cartões com o consumo no período:

- **"Custo calculado"**: tokens medidos multiplicados pela tarifa configurada. Não é confirmação do valor cobrado pelo provedor.
- **"Custo estimado"**: é uma conta aproximada, feita pelo Calango com base em preços conhecidos.
- **"Custo desconhecido"**: não há preço conhecido para essas execuções, então o gasto não pôde ser calculado.

Não trate o custo calculado nem o estimado como confirmação de cobrança. O piloto não tem cobrança para você.

### 4. Tela "Conversas"

Use para conversar direto com o agente.

1. Clique em "Nova conversa", escolha o agente e, se quiser, dê um título.
2. Escreva no campo "Escreva uma mensagem..." e clique em "Enviar".
3. A resposta vai aparecendo aos poucos. Enquanto o agente trabalha, o estado aparece como "Executando".
4. Para interromper, clique em **"Parar"**. A execução fica como "Parado".
5. Se uma execução falhar, aparece "Tentar novamente".

Se a conversa pedir algo que precisa da sua autorização, o estado fica "Aguardando sua aprovação". Veja a próxima seção.

### 5. Tela "Aprovações"

**O que é uma ação externa.** É qualquer coisa que o agente faria *fora* do Calango, em outro serviço ou arquivo: por exemplo, escrever em um sistema de teste. O Calango **não faz isso sozinho**: antes, ele para e pede a sua decisão.

Em "Aguardando decisão" cada pedido mostra a ação, o alvo, os argumentos, o "Digest da ação" (uma impressão digital que identifica exatamente o que foi pedido) e quando ele expira ("Expira em"). Valores secretos, como senhas, são escondidos pelo servidor antes de aparecerem.

- Clique em "Aprovar" para permitir ou em "Recusar" para negar.
- Se você não decidir até o prazo, o pedido vira "expirada" e a ação não acontece.

**Importante:** aprovar ou recusar **não executa a ação na hora**. A decisão fica registrada e a execução acontece depois, no fluxo do agente.

**O recibo.** Depois de decidir, aparece uma faixa com "Recibo" e o resultado:

- "Execução concluída": a ação foi feita.
- "Execução falhou": o agente tentou e deu erro.
- "A ação não foi executada": por exemplo, porque você recusou.
- "Decisão registrada. O recibo chega quando a execução terminar.": a decisão foi salva e a execução ainda não terminou.

Em "Decididas" você vê o histórico das decisões, com a data ("Decidida em"). Se ainda não houve execução, aparece "Sem recibo de execução até agora."

### 6. Se algo der errado

| O que você vê | O que significa | O que fazer |
|---|---|---|
| Aviso "reconectando" ("Reconectando ao nó. As mensagens não são duplicadas: o estado é recarregado por completo.") | A conexão caiu por um instante e o navegador está tentando voltar. | Espere alguns segundos. A tela se atualiza sozinha. Não precisa enviar de novo. |
| Aviso "offline" ("Sem conexão com o nó. O que já foi carregado continua visível; a tela se atualiza ao reconectar.") | Sem conexão com o ambiente. | Confira a sua internet e espere. Se durar mais de alguns minutos, avise a equipe. |
| "Sua sessão terminou. Entre de novo com um código de pareamento." ou "A sessão não vale mais. Entre de novo." | A sessão acabou. Ela dura no máximo 12 horas, acaba depois de 2 horas sem uso e também acaba se a equipe reiniciar o ambiente. | Peça um **novo código** à equipe e entre de novo. Suas rotinas e planos continuam salvos. |
| "Esta ação não é permitida para o acesso Web." | O navegador tem acesso limitado de propósito (por exemplo, não cria agentes). | Peça à equipe, se precisar daquilo. |
| "Muitas tentativas em pouco tempo. Aguarde e tente de novo." | Muitos cliques ou tentativas seguidas. | Espere um pouco. |
| "O nó falhou ao responder. Tente de novo." | Erro no ambiente. | Avise a equipe se a solicitação envolveu execução ou ação externa; não repita uma ação de resultado incerto. |

### 7. Sair

Clique em "Sair" no alto da tela. Isso encerra a sessão e remove este navegador da lista de dispositivos. Para voltar, você precisa de um novo código. Em computador compartilhado, saia sempre.

### 8. Dar feedback

O piloto dura sete dias. Esperamos que você:

- Gere o seu primeiro plano logo no primeiro contato e use o plano em outros dias, se ele ajudar.
- Anote, em suas palavras, o que ajudou e o que atrapalhou. Exemplos reais são o mais útil.
- Converse com a equipe em uma **entrevista curta** ao final.

Não coloque no plano dados que você não queira que a equipe veja, como senhas ou documentos. A equipe só registra informações sem dados pessoais (veja a Parte 2).

### Fora do piloto (ainda não existe)

Calendário, e-mail, aplicativos para celular ou Windows, cobrança e trabalho em grupo **não** fazem parte desta versão.

---

## Parte 2 — Para a equipe que conduz

Esta parte descreve a preparação, a demonstração de 02/12 e o registro de evidências. Não substitui os gates: nenhuma etapa aqui é aceite por si só.

### 1. Pré-requisitos

Confirme todos antes de convidar alguém.

1. **Nó de referência com TLS por proxy confiável.** O daemon não faz TLS. O piloto exige um proxy com terminação TLS na frente, que encaminhe `/web/` e `/v1` e envie `X-Forwarded-Proto: https` e o `Host` original. `CALANGO_TRUSTED_PROXIES` deve apontar para o proxy. Sem TLS, o login remoto é recusado (403). Em imagem com o daemon fora do loopback, o Web só liga com `CALANGO_WEB=1`, e **somente atrás desse proxy**. Detalhes em [WEB_PILOTO.md](WEB_PILOTO.md) seções 1 e 4.1.
2. **Um ambiente isolado por participante.** O daemon não é multitenant: use uma instância por pessoa, com banco, workspace, cofre, conta de provedor e sessão próprios. Não mapeie duas pessoas para o mesmo banco ([ONDAS_DE_ENTREGA.md](ONDAS_DE_ENTREGA.md), preflight técnico do piloto Web).
3. **Agente criado no desktop.** O Web só **lista** agentes: `POST /v1/agents` responde 403 para sessão de navegador. Crie o agente no Calango Desktop, com a conta de provedor, antes de entregar o link. Sem agente, a tela "Hoje" mostra "Nenhum agente configurado". Num VPS sem Desktop, use `deploy/prepare-agent.sh` ([Calango no VPS](../docs/guia/vps.md#5-criar-o-primeiro-agente-sem-o-desktop)).
4. **Provedor preparado, com perfil dedicado e orçamento aprovado.** Use um perfil exclusivo do piloto, sem dados reais de participante, e um teto de gasto aprovado. Sem autorização e orçamento, rode só com provider fake.
5. **Fuso e horário.** A rotina usa o fuso do nó. Combine com cada participante o horário desejado para evitar confusão.
6. **Validação visual feita.** O roteiro da seção 5 de [WEB_PILOTO.md](WEB_PILOTO.md) (390, 768 e 1440 px; dois temas; teclado; leitor de tela) é obrigatório antes do piloto. A evidência automatizada da seção 5.2 não o substitui.

### 2. Como gerar o código de pareamento

O código é gerado pela equipe, no Calango Desktop do nó do participante, nunca pelo Web (`/v1/pairing-codes` é negado para o navegador). Em um VPS sem Desktop, gere no servidor com `calango pairing-code --scope full` ([Calango no VPS](../docs/guia/vps.md)); os passos 1 a 3 abaixo valem só para o Desktop.

1. Abra o Calango Desktop e vá em **Dispositivos**.
2. Em "Parear novo dispositivo", escolha o acesso do novo dispositivo. Para o piloto use "Acesso total": o Web precisa conversar, criar rotina e decidir aprovações, e o servidor já limita o navegador a essas rotas, mesmo com esse escopo.
3. Clique em "Gerar código". O código vale 5 minutos e funciona uma vez; a tela mostra o tempo restante.
4. Envie ao participante o link individual e, **só na hora de entrar**, o código. Prefira um canal separado do link.
5. Depois do login, o navegador aparece em "Dispositivos pareados" como "Navegador" (ou o nome escolhido). Para cortar o acesso, use "Revogar": a sessão cai na chamada seguinte.
6. Se o participante perder a sessão (logout, 12 h de validade, 2 h sem uso, ou reinício do daemon), gere um novo código. As sessões ficam só na memória do processo.

A tela do Desktop menciona QR Code para celular; para o Web, digite o código.

### 3. Roteiro da demonstração de 02/12

A demonstração cobre o uso pessoal: **planejar o dia e revisar uma ação**. Use só capacidades reais do nó e dados sintéticos. Se não houver ambiente, registre o bloqueio e use fixtures, sem declarar homologação ([SPRINT_2026-12-02.md](SPRINT_2026-12-02.md), sprints 2 e 3).

**Ato 1 — planejar o dia**

1. Abrir o link individual em uma sessão nova do navegador e entrar com o código (mostrar que o código não aparece na URL).
2. Em "Hoje", criar a rotina "Planejar meu dia" com horário e fuso explícitos.
3. Clicar em "Executar agora", mostrar "Execução enfileirada" e o plano em "Último plano".
4. Mostrar o "Histórico" e os cartões de custo ("Custo calculado", "Custo estimado", "Custo desconhecido").
5. Mostrar "Pausar" e "Retomar".
6. Simular queda de rede: mostrar os avisos "reconectando"/"offline" e que o último plano continua disponível ao reconectar, sem mensagem duplicada.

**Ato 2 — revisar uma ação** (execução separada da rotina diária, em destino de teste controlado)

1. Em "Conversas", pedir ao agente uma ação externa contra o destino de teste.
2. Mostrar o estado "Aguardando sua aprovação" e que nada foi feito ainda.
3. Em "Aprovações", abrir o pedido e conferir ação, alvo, argumentos mascarados, digest e expiração.
4. Fazer duas variantes, se houver tempo: "Recusar" (resultado "A ação não foi executada", sem efeito no destino) e "Aprovar" (recibo "Execução concluída" ou "Execução falhou").
5. Mostrar que a decisão não aparece como execução concluída até o recibo chegar.

**Fechar com**: "Sair", o participante removido de "Dispositivos pareados" e um login com o mesmo código recusado ("Código inválido, já usado ou expirado").

### 4. Checklist das metas do piloto de sete dias (#188)

Marque cada item somente com evidência registrada. O texto-fonte é o do gate [#188](https://github.com/IAPro-Community/calango/issues/188).

**Antes de iniciar**

- [ ] Pré-requisitos da seção 1 confirmados e registrados (versão, ambiente, orçamento aprovado).
- [ ] Gates #31 e #175 autorizados e aprovados, e autorização expressa do PO para iniciar o piloto.
- [ ] Cinco pessoas **sem perfil técnico** convidadas, cada uma com ambiente isolado e identificador de piloto (ex.: P1 a P5).
- [ ] Guia (Parte 1) e canal de feedback entregues.

**Metas**

- [ ] **Ativação:** pelo menos **4 de 5** geraram o primeiro plano **sem ajuda ao vivo, em até 5 minutos** depois de receberem o acesso.
- [ ] **Uso repetido:** pelo menos **3 de 5** consultaram ou geraram planos em **três dias distintos** dentro dos sete dias.
- [ ] **Entrevista:** as **cinco** pessoas foram entrevistadas, com exemplos de valor e de atrito (decisões apoiadas pelo plano; situações em que ele foi ignorado ou atrapalhou).
- [ ] **Confiabilidade:** execução agendada, resultado persistido, diagnóstico, recuperação de falha e custo visível demonstrados.
- [ ] **Aprovação externa** demonstrada em destino controlado, em execução separada da rotina diária.

**Critérios de interrupção (parar o piloto na hora)**

- [ ] Ocorreu **ação externa sem aprovação**? Se sim, interromper.
- [ ] Houve **exposição de credencial**? Se sim, interromper.

Depois de interromper, registrar o incidente sem dados pessoais, revogar os dispositivos e avisar o PO. Não retomar sem decisão do PO.

**Leitura dos resultados** ([ONDAS_DE_ENTREGA.md](ONDAS_DE_ENTREGA.md)): se a ativação ficar abaixo da meta, corrigir o início da jornada na sprint seguinte. Se a ativação bater a meta e o uso repetido não, rever a utilidade do plano e o horário da rotina.

### 5. O que registrar como evidência (sem dados pessoais)

Registre na issue do gate, por participante, usando só o identificador de piloto (P1 a P5):

- Versão (SHA) e ambiente, em termos genéricos, sem endereços; CI do SHA exato; orçamento aprovado.
- Tempo até o primeiro plano e se houve ajuda ao vivo (sim/não).
- Dias em que consultou ou gerou planos (contagem e datas relativas, como "dia 1, dia 3, dia 6").
- Estados de falha observados e como a recuperação ocorreu.
- Custo do período (real, estimado e desconhecido), sem expor conta ou chave.
- Resultado das aprovações: decisão, resultado do recibo e prova de que "recusar" não gerou efeito.
- Resumo da entrevista: exemplos de valor e de atrito, em palavras genéricas.
- Capturas de tela (390, 768 e 1440 px; dois temas) **só com dados sintéticos**.
- Limitações: o que usou provider fake, o que foi manual, o que ficou sem verificação.

**Não registrar:** nomes, e-mails ou contatos; texto das pendências ou dos planos dos participantes; códigos de pareamento; tokens, chaves ou conteúdo do cofre; hosts, IPs e endereços do ambiente; conteúdo bruto de logs. Os logs e capturas devem ser revisados antes de anexar a uma issue pública.

### Fora do piloto (fase futura)

Criação de agente pelo Web (depende de decisão e de portão próprios), calendário, e-mail, ambiente de desenvolvimento supervisionado, colaboração, cobrança, Windows e mobile ficam nas ondas correspondentes, nessa ordem. Nada disso é prometido ao participante.

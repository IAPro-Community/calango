# Piloto Web — primeiros passos

Este guia descreve o **candidato** do piloto v0.2.0, ainda sujeito a #31, #175 e #188. Não é um anúncio de release. A equipe fornece um link HTTPS individual para um nó de teste e um código de pareamento de uso único. Nunca compartilhe código, cookie, token ou chave de provedor.

## Primeira jornada
1. Abra o link e use o código de pareamento; informe um nome para seu navegador.
2. Em **Hoje**, crie a rotina **Planejar meu dia** com o agente preparado pela equipe. Escreva pendências não sensíveis, escolha o horário e use **Executar agora**: a execução entra na fila e começa em até 30 segundos; o plano aparece no histórico quando a resposta termina.
3. Leia a resposta e confira o histórico. Se quiser, pause/retome a rotina. A tela indica o fuso horário do nó.
4. Em **Conversas**, peça um trabalho pequeno e confira a resposta. Para desenvolvimento, solicite análise ou revisão de um material de teste autorizado; não use produção nem espere worktree/PR automático nesta versão.
5. Em **Aprovações**, revise ação, alvo e argumentos antes de decidir. Uma decisão aprovada não significa ação concluída; procure o recibo. A tela **Hoje** mostra no topo o bloco **Aguardando decisão** com o que está pendente.
6. Confira uso e custo: **Custo calculado**, **Custo estimado** e **Registros com custo desconhecido** são diferentes. Desconhecido não significa grátis.
7. Ao terminar, use **Sair**. Se o nó reiniciar, a sessão termina: solicite novo pareamento. Em caso de erro, não envie repetidamente a mesma ação sensível; fale com a equipe.

## Exemplos de pedidos
- “Organize estas três pendências por prioridade, indique a próxima ação e o que depende de mim.”
- “Revise esta descrição de bug e proponha passos de reprodução e critérios de aceite.”
- “Analise este trecho de código de exemplo, identifique riscos e proponha testes. Não faça alterações externas.”

## Feedback do piloto
Informe dia, versão fornecida, navegador, passo, resultado esperado/observado e se conseguiu continuar sozinho. Não envie credenciais, conversas pessoais ou dados de produção. A equipe registra aceite, incidentes e limitações no [gate #188](https://github.com/IAPro-Community/calango/issues/188). A homologação com provider real, isolamento e TLS é responsabilidade da equipe; o participante não precisa configurar essas ferramentas.

Veja [segurança e roteiro técnico](../../DEV/WEB_PILOTO.md) e [privacidade](privacidade.md).

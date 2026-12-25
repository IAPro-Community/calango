# Linha de comando

O executável `calango` também conversa com o daemon que já está rodando neste computador. Ele usa a mesma API do app e segue as mesmas aprovações: nenhum comando aprova uma ação por você.

## Antes de começar

- O daemon precisa estar no ar. O app desktop faz isso ao abrir.
- O executável do daemon não precisa estar no `PATH`. Use o caminho completo ou configure a variável `CALANGO` abaixo.
- O comando lê o token no cofre do sistema. Em script sem cofre, defina `CALANGO_TOKEN`; não grave o token em arquivo nem em histórico.
- Só funciona com o daemon desta máquina. Outro endereço em `CALANGO_ADDR` é recusado.

## Comandos

Em Bash, escolha uma das duas alternativas. A partir do código, no diretório raiz do repositório:

```bash
CALANGO=./bin/calango
```

Ou, se instalou o pacote `.deb` no Linux:

```bash
CALANGO=/opt/Calango/resources/bin/calango
```

No AppImage o caminho depende de onde o pacote está montado; use o caminho efetivo do daemon nesse caso. No Windows, os exemplos de Bash precisam de adaptação.

```bash
"$CALANGO" agents list
"$CALANGO" conversations list --q contrato
```

Copie o ID do agente retornado pela listagem e substitua o valor de `AGENT_ID`. O comando a seguir envia uma mensagem e pode iniciar uma execução real com consumo de modelo:

```bash
AGENT_ID='cole-aqui-o-id-do-agente'
"$CALANGO" ask "$AGENT_ID" "Resuma o plano de hoje" --wait --timeout 60s
```

Copie o ID da execução retornada (`run.id`) e substitua `RUN_ID`:

```bash
RUN_ID='cole-aqui-o-id-da-execucao'
"$CALANGO" run get "$RUN_ID"
"$CALANGO" run wait "$RUN_ID" --timeout 60s
```

Para solicitar a parada dessa execução, se necessário:

```bash
"$CALANGO" run stop "$RUN_ID"
```

Para parear um dispositivo novo, gere um código de uso único. A saída é só o código, e o escopo é obrigatório ([Pareamento](pareamento.md)):

```bash
"$CALANGO" pairing-code --scope read
```

Nos demais comandos a saída é JSON. `ask` abre uma conversa nova; use `--conversation "$CONVERSATION_ID"` para continuar uma existente, após atribuir a essa variável o ID da conversa. Se a mensagem tiver palavras que começam com `-`, coloque as opções antes da mensagem e `--` imediatamente antes dela.

Para repetir um envio com segurança, use `--idempotency-key` junto com `--conversation`: a mesma chave devolve a mesma mensagem, sem executar de novo.

| Código de saída | Significado |
|---|---|
| 0 | concluído |
| 1 | erro de uso, de conexão ou do daemon |
| 2 | a execução falhou ou foi parada |
| 3 | a execução espera a sua aprovação no app |
| 4 | o prazo acabou; a execução continua |

## Controle por MCP

`"$CALANGO" mcp-control` é um servidor MCP por stdio para outra ferramenta consultar o Calango. Por padrão ele só lê: agentes, conversas e estado das execuções.

- `CALANGO_MCP_ALLOW_SEND=1` libera o envio de mensagens.
- `CALANGO_MCP_ALLOW_CONTROL=1` libera parar uma execução.

Com `CALANGO_MCP_ALLOW_SEND=1`, `send_message` exige o `conversation_id` de
uma conversa existente, selecionada com `list_conversations`, além de
`text` e `idempotency_key`. Informar apenas o agente não basta: o envio
não cria uma conversa automaticamente. Se a resposta se perder, repita
os mesmos valores de `conversation_id`, `text` e `idempotency_key`,
inclusive após reiniciar o MCP. O envio não habilita `stop_run`, que exige
separadamente `CALANGO_MCP_ALLOW_CONTROL=1`.

Aprovações, cofre e permissões nunca são expostos por esse servidor.

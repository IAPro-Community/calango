# Linha de comando

O executável `calango` também conversa com o daemon que já está rodando neste computador. Ele usa a mesma API do app e segue as mesmas aprovações: nenhum comando aprova uma ação por você.

## Antes de começar

- O daemon precisa estar no ar. O app desktop faz isso ao abrir.
- A partir do código, o executável é `bin/calango`. No pacote Linux, é `/opt/Calango/resources/bin/calango`.
- O comando lê o token no cofre do sistema. Em script sem cofre, defina `CALANGO_TOKEN`; não grave o token em arquivo nem em histórico.
- Só funciona com o daemon desta máquina. Outro endereço em `CALANGO_ADDR` é recusado.

## Comandos

```bash
calango agents list
calango conversations list --q contrato
calango ask <id-do-agente> "Resuma o plano de hoje" --wait --timeout 60s
calango run get <id-da-execução>
calango run wait <id-da-execução> --timeout 60s
calango run stop <id-da-execução>
```

A saída é JSON. `ask` abre uma conversa nova; use `--conversation <id>` para continuar uma existente. Se a mensagem tiver palavras que começam com `-`, coloque `--` antes dela.

Para repetir um envio com segurança, use `--idempotency-key` junto com `--conversation`: a mesma chave devolve a mesma mensagem, sem executar de novo.

| Código de saída | Significado |
|---|---|
| 0 | concluído |
| 1 | erro de uso, de conexão ou do daemon |
| 2 | a execução falhou ou foi parada |
| 3 | a execução espera a sua aprovação no app |
| 4 | o prazo acabou; a execução continua |

## Controle por MCP

`calango mcp-control` é um servidor MCP por stdio para outra ferramenta consultar o Calango. Por padrão ele só lê: agentes, conversas e estado das execuções.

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

# Pareamento de dispositivos

Parear é dar a outro dispositivo um token próprio para falar com o seu nó Calango, com escopo limitado e que pode ser revogado sozinho.

## Disponível hoje

O pareamento já existe na API do nó e o desktop tem uma tela de dispositivos: lista/revogação e geração de QR Code com código de uso único e expiração. O PR #185 integra essa fundação; o aplicativo móvel, armazenamento do token no keychain móvel e transporte remoto ainda dependem de homologação.

### Como funciona

- Um dispositivo com escopo `full` gera um **código de pareamento**: 8 caracteres, uso único, vale 5 minutos.
- O novo dispositivo troca o código por um **token de dispositivo** em `POST /v1/pair`. O token aparece só nessa resposta; o nó guarda apenas o hash.
- A troca do código exige HTTPS fora de loopback. HTTP só funciona em conexão direta pelo próprio dispositivo local; proxies confiáveis precisam informar HTTPS.
- A rota de pareamento aceita no máximo 5 tentativas por minuto por origem.
- Dez códigos errados em sequência, de qualquer origem, anulam os códigos pendentes. Gere outro no nó.
- Ao reiniciar o daemon, códigos ainda pendentes são anulados e registrados na auditoria. Isso impede que uma credencial sobreviva ao contador de tentativas em memória, que reinicia junto com o processo.
- Escopos:

| Escopo | Pode |
|---|---|
| `full` | tudo, inclusive gerar códigos e gerenciar dispositivos |
| `approve_only` | listar e decidir aprovações |
| `read` | consultar dados do nó, como agentes, memórias, conversas, rotinas e arquivos dos worktrees de projetos autorizados, sem alterar nada; não vê aprovações nem dispositivos, mas exporta a auditoria, que registra pedidos e decisões |

### Passo a passo (nó local, Linux)

Com o app aberto (ou o processo `calango` rodando), gere um código com o escopo que o dispositivo vai ter. O escopo é obrigatório:

```bash
./bin/calango pairing-code --scope approve_only
```

No dispositivo novo, troque o código pelo token:

```bash
curl -s -X POST http://127.0.0.1:7317/v1/pair \
  -H 'Content-Type: application/json' \
  -d '{"code":"<código>","device_name":"Meu notebook","platform":"web"}'
```

`platform` aceita `desktop`, `ios`, `android` ou `web`. Guarde o `token` da resposta num lugar seguro: ele não aparece de novo.

Liste e revogue dispositivos com o token local (ou de um dispositivo `full`). O primeiro comando só lê o token, sem registrar em log:

```bash
TOKEN=$(./bin/calango print-token)
curl -s http://127.0.0.1:7317/v1/devices -H "Authorization: Bearer $TOKEN"
curl -s -X DELETE http://127.0.0.1:7317/v1/devices/<device_id> -H "Authorization: Bearer $TOKEN"
```

Depois de revogado, o dispositivo recebe `401` na próxima chamada. Um código já usado também recebe `401`.

> [!WARNING]
> O nó local escuta só em `127.0.0.1`, e o app desktop não aceita outro endereço. Para parear um dispositivo de outra máquina, o nó precisa estar num VPS atrás de TLS ([Calango no VPS](vps.md)). Nunca exponha a porta 7317 sem TLS.

### Trocar o token local

`POST /v1/auth/rotate-token` troca o token local na hora; o antigo para de funcionar e todo cliente que o usava precisa do novo. A resposta mostra o novo token uma vez. Se ela se perder, rode `calango print-token` na máquina do nó: o comando imprime o token vigente (o app desktop e o `docker exec` do [VPS](vps.md) usam o mesmo caminho).

## Fases futuras

- Consumo do QR Code e app de celular para iOS e Android (fase 2).
- Transporte remoto entre dispositivos sem abrir porta pública (fase 2; decisão de transporte pendente).

## Veja também

- [`DEV/SPECS/modules/pairing-auth.md`](../../DEV/SPECS/modules/pairing-auth.md): especificação do módulo.

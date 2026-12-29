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

## Remote Connect no computador do proprietário

O recurso vem desligado. O pareamento local continua disponível sem um registro externo. A ativação exige um registro HTTPS compatível com o IAPro-SDK, um endpoint Quick Tunnel já configurado pelo operador e o cliente web compilado.

1. Com o daemon parado, no perfil que vai hospedar as sessões, execute `calango remote-provision`. O comando cria a identidade no cofre na primeira execução e reutiliza a mesma nas próximas. Cadastre no registro apenas os três campos públicos impressos (`host_id`, `public_key` e `publisher_hash`).
2. Configure `CALANGO_REMOTE_CONNECT_ORIGIN` com a origem HTTPS estável do registro e `CALANGO_REMOTE_CONNECT_ENDPOINT` com a origem HTTPS do túnel ativo, sem caminho. O Calango valida o cadastro na inicialização. Ele não cria o túnel.
3. Mantenha o daemon no loopback. Se um proxy terminar o TLS, preserve o Host, substitua os cabeçalhos encaminhados pelo cliente e marque o protocolo HTTPS com `X-Forwarded-Proto`. Em `CALANGO_TRUSTED_PROXIES`, confie apenas no endereço do proxy. Bloqueie o acesso direto de terceiros à porta do daemon.
4. Defina `CALANGO_REMOTE_CONNECT_ENABLED=true` e inicie o daemon. Em **Dispositivos**, use o painel local para criar um convite. Escolha a menor permissão necessária e confira o código com o outro aparelho antes de aprovar. Revogue o acesso no mesmo painel.
5. Para administrar pelo navegador, abra uma sessão local com acesso completo diretamente pelo loopback. Solicite o código e digite-o no aplicativo desktop do mesmo computador em até um minuto. A aprovação vale por cinco minutos apenas naquela sessão. Uma sessão remota não recebe essa permissão.

Um link de entrada contém um código de uso único no fragmento, válido por um minuto. Não compartilhe a URL nem registre o fragmento em logs. O navegador remove o fragmento antes da troca por cookie. A revogação invalida as sessões do dispositivo. Ao parar o host, as sessões e os códigos remotos perdem a validade. Para desativar o recurso, remova a variável de ativação, reinicie o daemon e encerre o túnel externo.

### Uso simultâneo de uma conta no Calango e no Nexus

Por padrão, cada produto controla suas próprias reservas. Para coordenar o início de trabalhos na mesma conta verificada, defina `IAPRO_SHARED_LEASE_DIR` nos dois processos com o mesmo caminho absoluto para uma pasta privada do mesmo usuário. Não use uma pasta de rede. A pasta coordena as reservas e não compartilha banco, credenciais, login ou cofre.

### Instalação para desenvolvimento

O painel usa o alias `@iapro/sdk-react` de `@iapro-community/sdk-react@0.2.0`. Execute `npm ci` com scripts habilitados. Se o GitHub Packages exigir acesso, o instalador usa o Go para baixar o módulo público IAPro-SDK v0.2.0 e instalar os arquivos equivalentes. Ele confere a soma do módulo e o conteúdo do pacote. Se a verificação falhar, a instalação para.

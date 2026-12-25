# Piloto Web do Calango — contrato de transporte, segurança e validação

Escopo: o cliente Web (`apps/web`) servido pelo próprio daemon em `/web/`, na mesma origem
da API (`/v1`). Este documento registra o que o piloto exige do ambiente, o que o servidor
impõe hoje e o que continua bloqueado para homologação. Não é aceite de piloto: as
pendências abaixo são explícitas.
O passo a passo para participantes e para a equipe está em [GUIA_PILOTO_WEB.md](GUIA_PILOTO_WEB.md).

## 1. Transporte e origem

- O daemon escuta em `127.0.0.1` (`CALANGO_ADDR`) e, nesse endereço, serve o cliente
  Web em `/web/`. Em qualquer outro endereço (por exemplo `0.0.0.0`, como na imagem do
  nó) o Web **fica desligado**, a menos que `CALANGO_WEB=1` seja definido: um nó
  exposto na internet não deve publicar a tela de login sem proxy e TLS.
- O piloto **precisa de um proxy TLS**
  (terminação de TLS na borda) expondo um único host, por exemplo
  `https://calango.<dominio>/`, encaminhando `/web/` e `/v1` para o daemon local.
- **Por que o TLS é obrigatório**: o cookie de sessão (`calango_web_session`) é
  `HttpOnly` e `SameSite=Strict`. Fora de HTTP direto no loopback, o servidor exige TLS
  antes de consumir o código de pareamento ou aceitar a sessão e emite `Secure`.
  A exceção local exige tanto o Host quanto o peer TCP em loopback, sem cabeçalhos
  de encaminhamento (`internal/api/web_sessions.go`).
- O proxy deve encaminhar o cabeçalho `X-Forwarded-Proto: https` e o `Host` original;
  configure `CALANGO_TRUSTED_PROXIES` com a rede/endereço efetivo do proxy. O daemon
  só confia no protocolo encaminhado por peers autorizados e compara o esquema e Host
  de `Origin` com o transporte efetivo (403 para origem cruzada).
- Não publique a porta do daemon na internet. Um proxy no mesmo host pode usar
  loopback; no Compose do instalador, Caddy usa a rede privada do Compose. Um proxy
  em outro host não alcança o loopback do daemon: precisa de um caminho privado e
  protegido até ele, sem abrir a API ao público. Use `CALANGO_WEB=1` se o daemon
  escutar fora do loopback, só atrás do proxy TLS confiável.

No VPS montado pelo instalador oficial, use `--enable-web` para alimentar
`CALANGO_WEB=1` no Compose; sem opção o padrão é desligado. A escolha é mantida
em reinstalações e `--disable-web` a revoga, sem afetar o volume. Antes de
convidar participantes, confira `https://<domínio>/web/` e que o asset
`/web/theme-boot.js` responde 200 como JavaScript via Caddy com o certificado confiável,
não como fallback HTML. Veja a [pré-checagem](../docs/guia/vps.md#6-pré-checagem-do-piloto-web-somente-em-ambiente-autorizado). Um
`/healthz` bem-sucedido só confirma que o daemon está saudável. O instalador não
monta automaticamente ambientes independentes para participantes.

## 2. CSP e cabeçalhos atuais

O handler estático (`internal/webui/webui.go`) responde com:

```
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline';
  img-src 'self' data:; font-src 'self'; frame-ancestors 'none'; base-uri 'none';
  form-action 'self'; object-src 'none';
  connect-src 'self' ws://<host-da-requisição> wss://<host-da-requisição>
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
X-Frame-Options: DENY
```

O índice é `Cache-Control: no-store`; os assets com hash são `immutable` por um ano.

`connect-src` é `'self'` mais o `ws:`/`wss:` **da própria origem da requisição**: o
cliente fala apenas com o host que serviu a página, nunca com outro. `'self'` já cobre o
WebSocket same-origin na CSP 3 (o Chrome headless do piloto abriu `ws://127.0.0.1:7441`
sem erro), mas o Safari não casa `ws:` com `'self'`; a linha explícita cobre esse caso
sem abrir nada. O `Host` da requisição é validado por regexp antes de entrar na
política: um `Host` hostil é descartado e a política fica só com `'self'`.

`font-src` é `'self'` sem `data:`: por isso o build do Web não embute nada como data: URI
(`assetsInlineLimit: 0` no `apps/web/vite.config.ts`) — toda fonte é um arquivo em
`/web/assets/`. Uma fonte embutida seria bloqueada pelo navegador e o texto cairia na
fonte do sistema.

**O que estreitar quando houver domínio definido**: remover `style-src 'unsafe-inline'` se
a tela passar a não usar atributo de estilo. `script-src` já é `'self'` (o tema inicial é
um script externo, `theme-boot.js`, justamente para não depender de script inline).

O handler serve arquivos reais da raiz do build (`/web/theme-boot.js` como
`text/javascript`) e responde **404** para um caminho com extensão que não existe; o
fallback para o `index.html` vale só para rotas sem extensão (rotas do cliente).

## 3. Sessão

- A sessão vive **na memória do processo**: um restart do daemon encerra todas as
  sessões e o navegador precisa parear de novo (`POST /v1/web/session` com um código de
  emparelhamento de uso único, gerado no desktop em Dispositivos).
- Validade: 12 h desde a criação, 2 h sem uso, no máximo 32 sessões simultâneas.
- O navegador nunca recebe o token do nó nem o token do dispositivo: só o id opaco da
  sessão (no cookie) e o token CSRF (no corpo da resposta, em memória).
- Encerrar: `DELETE /v1/web/session`. Com sessão válida, o logout exige o header
  `X-CSRF-Token` (é uma escrita); sem sessão, só limpa o cookie. Revogar o dispositivo no
  desktop derruba a sessão na chamada seguinte.
- Cada login pareia um dispositivo `web`. Quando a sessão termina por logout, expiração
  ou ociosidade, o daemon revoga esse dispositivo; no boot, revoga os dispositivos `web`
  que sobraram do processo anterior. Assim nenhum token de dispositivo Web fica válido
  sem uma sessão, e a lista de Dispositivos não acumula navegadores antigos.
- O cookie leva `Secure` em HTTPS. HTTP só é permitido diretamente no loopback; acesso
  remoto sem TLS, inclusive com cabeçalho de proxy forjado, é recusado com 403.
- O limite de tentativas de login conta **apenas falhas** (5 por minuto por origem); um
  código válido não consome a cota.

## 4. Rotas permitidas e negadas ao navegador

Permitidas (allowlist em `webRouteAllowed`, `internal/api/web_sessions.go`):

```
GET  /v1/agents                     GET  /v1/provider-accounts
GET  /v1/conversations              GET  /v1/conversations/{id}/messages
POST /v1/conversations              POST /v1/conversations/{id}/messages
GET  /v1/runs/{id}                  POST /v1/runs/{id}/stop
POST /v1/runs/{id}/retry            GET  /v1/approvals
POST /v1/approvals/{id}/decide      GET  /v1/routines
POST /v1/routines                    PATCH /v1/routines/{id}
POST /v1/routines/{id}/run           GET  /v1/routines/{id}/runs
GET  /v1/usage                       GET  /v1/events (WebSocket)
GET  /v1/web/session
```

Negadas no servidor (403 para sessão de navegador, mesmo com escopo `full`):
`POST /v1/agents`, `/v1/auth/rotate-token`, `/v1/pairing-codes`, `/v1/devices`,
`/v1/vault`, `/v1/provider-accounts/{id}/*`, `/v1/maestro/*`, `/v1/pty/*`,
`/v1/skill-imports`, `/v1/audit/export`. O navegador **lista** agentes (`GET
/v1/agents`) mas **não cria**: a criação de agente fica no desktop, onde há a conta de
provedor e o portão de aprovação. Habilitar isso no Web é decisão pendente do maestro e
exigiria um portão próprio; enquanto não houver decisão, o padrão é negar.

### 4.1 Como ligar o Web

| Ambiente | Endereço do daemon | Web em `/web/` |
|---|---|---|
| Piloto local (proxy na mesma máquina) | `127.0.0.1:7317` | ligado por padrão |
| Imagem do nó (VPS) | `0.0.0.0:7317` | desligado; ligar com `CALANGO_WEB=1` **somente** atrás de proxy com TLS |

## 5. Roteiro de validação visual (obrigatório antes do piloto)

Executar com o daemon servindo o build (`npm run web:build` antes de `go build`) e o
navegador em três larguras — **390 px, 768 px e 1440 px** — nos **dois temas** (dark e
solar claro, alternados no cabeçalho) e com a preferência "seguir o sistema" ativa:

1. **Login**: código inválido mostra erro recuperável; código válido entra; o código não
   aparece na URL, no `localStorage` nem no console.
2. **Hoje**: criar a rotina “Planejar meu dia” com horário e fuso do nó explícitos;
   executar agora; pausar/retomar; ler o último plano e o histórico.
3. **Conversas**: enviar mensagem, ver o streaming, cancelar, reconectar (desligar a
   rede) e confirmar que a mensagem não aparece duas vezes.
4. **Aprovações**: ver ação, alvo, argumentos, digest e expiração; aprovar e conferir o
   recibo (a decisão não aparece como execução concluída).
5. **Teclado**: Tab percorre login → navegação → ações → conteúdo; o foco é visível
   (contorno de 3 px) e nunca fica escondido; “pular para o conteúdo” funciona.
6. **Leitor de tela**: mensagens com `role="log"` e `aria-live="polite"`; erros com
   `role="alert"`; estados de conexão (“reconectando”, “offline”) anunciados.
7. **Sem flash de tema** ao recarregar em tema claro; sem overflow horizontal em 390 px;
   zoom 200 % sem corte de conteúdo.

Capturar screenshots (dark e solar, 390/768/1440) sem dados pessoais: o gate de
`design.md` para #175 exige evidência visual real. Sem ela, #175 **não** é aceito.

### 5.1 O que já foi verificado no navegador real (automático)

Uma sondagem com Chrome headless (Playwright), contra o binário do daemon com o build do
Web embutido, confirmou:

| Verificação | Resultado |
|---|---|
| `/web/theme-boot.js` | 200 `text/javascript` (o tema entra antes da primeira pintura) |
| Login com código de pareamento | entra no shell; a sessão vem do cookie HttpOnly |
| WebSocket same-origin `ws://<host>/v1/events` | **abriu** sob `connect-src 'self'` + host explícito |
| `POST /v1/agents` com cookie + CSRF | **403** (o navegador não cria agente) |
| `POST /v1/routines` com cookie + CSRF | **404** (rota permitida; erro de agente, não de rota) |
| `DELETE /v1/web/session` sem CSRF, com sessão | **403** |
| `DELETE /v1/web/session` sem sessão | **204** (idempotente) |
| Fonte da UI | carregada do `/web/assets/` (sem `data:` bloqueado pelo CSP) |

O roteiro da seção 5 continua obrigatório para o aceite: nada aqui substitui a comparação
visual nas três larguras nem a sessão com provider real.

### 5.2 Evidência automatizada do gate (#188)

`apps/desktop/e2e/web-gate.spec.ts` roda em navegador real, contra o daemon com o build
embutido e o provider fake, e cobre os critérios que antes só tinham teste unitário:

| Critério | Teste | Como é provado |
|---|---|---|
| Reconexão não duplica mensagem | `queda e reconexão anunciam o estado` | o socket `/v1/events` é cortado por `routeWebSocket`; o aviso com `webConnectionReconnectingHint` aparece, some quando o socket volta, e a resposta continua aparecendo **uma** vez (o hub não reenvia: quem reconecta recarrega por REST) |
| Aprovação negada não executa | `negar aprovação não executa a ação` | o conector MCP fake só escreve o arquivo de efeito quando a ferramenta é invocada; depois de `Decline`, `outcome = not_run`, o arquivo não existe e a tela mostra o recibo |
| Plano diário com histórico e custo | `plano diário mostra histórico e custo` | cria a rotina, executa agora, vê o estado `done` no histórico, os três cartões de custo e `/v1/usage?group_by=routine` com tokens > 0 |

Resultado local (30/11/2026, `develop` `2453814`): `npx playwright test web-gate.spec.ts`
— 3 passed em 52,8 s. O job `desktop-e2e` da CI executa o arquivo junto com o resto da
suíte, sem exceção de plataforma.

Fora do alcance automático, e por isso ainda manual: provider real e orçamento, proxy com
TLS, acesso por duas pessoas distintas, leitor de tela e as capturas em 390/768/1440 px.

### 5.3 Ensaio de TLS e isolamento (#204)

`node scripts/gate-web-tls.mjs --binary <calango com o Web embutido>` sobe dois nós, um por
participante, atrás de um Caddy real com CA interna. Confere o certificado, a recusa de login
em HTTP, o cookie `Secure`, a CSP, o CSRF, o WebSocket, as rotas negadas, a revogação, o
reinício do nó e que a sessão e o código de um participante não valem no nó do outro.
Resultado local (24/12/2026): 26 de 26 verificações. O ensaio não substitui o nó de
referência com certificado público, duas pessoas reais nem o aceite humano.

## 6. Bloqueios de homologação (não contornar no piloto)

1. **TLS não existe no daemon**: exige proxy confiável. A aplicação recusa login remoto
   em HTTP (403); a implantação real do piloto ainda exige homologação do proxy e TLS.
2. **#175 sem aceite visual**: falta a captura de tela real (seção 5).
3. **Criação de agente pelo Web não existe**: `POST /v1/agents` responde 403 para sessão
   de navegador (o Web só lista), e as rotas de conta de provedor são de privilégio. O
   agente é criado no desktop e o Web usa o mesmo agente e o mesmo gateway. **Decisão
   pendente do maestro**: habilitar criação pelo Web exigiria um portão de aprovação
   próprio; até a decisão, o padrão é negar.
4. **Provider real não exercitado**: o piloto precisa de um perfil dedicado, com
   orçamento aprovado e sem dados reais de participante (regra do plano overnight).
5. **E2E de navegador (#187/#188)**: a suíte Playwright integrada ao CI passou no
   candidato `4df0750f` (run 46400287179); o recorte do gate — reconexão, aprovação
   negada e plano com histórico/custo — está em `web-gate.spec.ts` (seção 5.2). A
   execução usa provider fake; o endurecimento de transporte requer nova validação.
   Aceite humano e piloto seguem pendentes.

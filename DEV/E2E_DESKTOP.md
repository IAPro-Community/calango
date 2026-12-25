# E2E do desktop (Playwright Electron)

Issue #119. Os testes abrem o app desktop compilado (`apps/desktop/dist`) com o daemon real (`bin/calango`) e um provider fake determinístico. Nenhum teste usa o perfil, o keyring ou uma conta real.

## Como rodar

```bash
npm ci
npm run web:build
npm run desktop:build
npm run desktop:e2e
```

`web:build` gera os assets atuais e os copia para `internal/webui/assets`, que o daemon
embute no binário. O build do Desktop, sozinho, pode reutilizar assets Web locais antigos
e produzir um E2E que não representa o código-fonte atual.

As entradas `desktop:e2e`, `desktop:e2e:headless` e `test:e2e` do workspace exigem Linux com
Xvfb, xvfb-run e xauth. Sem esses programas, a suíte para **antes** de abrir qualquer janela.
O wrapper cria um `XDG_RUNTIME_DIR` privativo e descartável e remove o display e a sessão
Wayland herdados. A configuração do Playwright e a fixture confirmam o processo Xvfb;
a fixture também confirma o display, a ausência de Wayland e o uso de X11 no processo principal
de cada Electron. Não se deve chamar o Playwright diretamente. A porta do catálogo é
20000 + o número do display virtual; suítes simultâneas não compartilham o catálogo.
A CI usa a mesma entrada pública. As capturas não substituem aceite visual humano.

O wrapper resolve `env` pelo caminho padrão do sistema (`command -p env`), evitando
um script homônimo no PATH que retorne sucesso sem iniciar a suíte. O servidor do
catálogo não observa arquivos durante E2E: o código é um snapshot fixo, sem hot reload.
No desenvolvimento normal, apenas saídas de pacote e artefatos E2E ficam fora do watcher.
Isso evita consumir watchers com árvores Electron extraídas; não altera sandbox, CSP
ou comportamento do aplicativo compilado.

## Isolamento

Cada teste recebe um ambiente novo, criado pela fixture `apps/desktop/e2e/app.ts`:

- `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME` e `CODEX_HOME` em um diretório temporário, apagado no fim;
- `CALANGO_DATA_DIR` próprio, com banco SQLite novo;
- `CALANGO_VAULT_KEY` aleatória, então o daemon não toca o keyring do sistema;
- `CALANGO_ADDR` em uma porta livre de `127.0.0.1`;
- locale `en-US`; os textos esperados vêm de `packages/i18n/messages.json`.

## Provider e conector fake

- `e2e/fixtures/bin/codex` coloca `e2e/fixtures/fake-codex.mjs` no `PATH` no lugar da CLI do Codex. `codex login status` sempre responde logado. `codex exec` lê o prompt e responde um texto fixo. A última linha do prompt com marcador escolhe o comportamento: `[e2e:slow]` fica rodando até ser encerrado (cancelamento) e `[e2e:tool]` chama a ferramenta `create_note` pelo endpoint MCP da execução e espera a aprovação.
- `e2e/fixtures/fake-mcp.mjs` é um servidor MCP stdio mínimo com uma ferramenta de escrita (`create_note`). O teste de aprovação registra o conector e a permissão `write` pela API local, porque ainda não há tela para conectores.

## Fluxos cobertos

| Teste | O que verifica |
|---|---|
| onboarding | conta Codex e agente criados pela interface; ponte `window.calango` só com os seis métodos esperados; sem `require`, `process` ou `ipcRenderer` no renderer; IPC rejeita argumento inválido; `window.open` e navegação para fora de `app://calango` são bloqueados |
| protocolo app | o protocolo nativo serve HTML com CSP, devolve404 para arquivo ausente/host inválido e403 para caminho fora da raiz; usa `net.fetch` real do Electron, sem mock do handler |
| chat e uso | mensagem enviada, resposta do provider fake exibida, execução `done` e linha de uso com tokens |
| cancelamento | execução lenta parada pelo botão; status `stopped` e sem resposta |
| aprovação | escrita pelo conector deixa a execução em `waiting_approval`; o item Aprovações do menu passa a descrever 1 pendente sem mudar o nome acessível; aprovação pela conversa conclui a execução com o resultado da ferramenta; fila e contador vazios depois; arquivo de efeitos comprova uma única escrita e segunda decisão retorna 409 |
| recusa | conector não grava antes da decisão nem depois da negativa; resultado `denied/not_run`, tentativa de aprovar depois retorna 409 |
| decisões concorrentes | duas chamadas simultâneas para aprovar o mesmo snapshot; somente uma aceita, outra retorna 409 e o conector grava uma única vez |
| tema | tema claro escolhido em Configurações aplica na hora e continua depois de recarregar; "seguir o sistema" acompanha o `prefers-color-scheme` |
| terminal | sessão PTY aberta pela tela, comando executado no shell com a saída na tela, sessão encerrada |
| rotinas | rotina por intervalo criada, pausada e retomada |
| queda do daemon | `SIGKILL` no daemon; app mostra "tentando de novo", sobe outro processo, mantém os dados e a conversa funciona com o token novo |
| segredos | chave Anthropic fake não aparece no DOM, no `localStorage`, no `sessionStorage`, na listagem do cofre nem nos logs; a chave do cofre e o token da API também não aparecem nos logs |

## Falhas

Só falhas guardam evidência em `apps/desktop/e2e-results/`: trace do Playwright (`trace.zip`), screenshot e o log do processo Electron (inclui a saída do daemon). Na CI esses arquivos sobem como artefato `desktop-e2e-falhas` por 7 dias. Todos os dados desses arquivos são fake. Para abrir um trace: `npx playwright show-trace <arquivo>`.

O log também é gravado como `electron.log` antes de encerrar o tracing. Assim uma
queda do próprio Electron não apaga o diagnóstico quando `tracing.stop` falha.

O bootstrap captura o construtor `Response` no contexto principal antes de registrar
`protocol.handle` (#327). Assim o callback nativo não é o primeiro a carregar os
Web globals lazy do Node/Undici. O construtor real também produz as respostas de
erro; não há polyfill, mutação de globais, retry ou redução de sandbox/CSP.
O onboarding e `e2e/protocol.spec.ts` podem ser exercitados em boots frios com:

```bash
npm run desktop:e2e -- --retries=0 --grep 'protocolo app:|onboarding' --repeat-each=20 --max-failures=1
```

## Limitações

- Só Linux. A fixture acha o processo do daemon com `pgrep`, e o wrapper `codex` é um script shell. A matriz nativa completa fica para a #120, e o instalador Windows tem smoke próprio na #116.
- O provider é fake. A homologação com provider real é autorizada à parte, na #41.
- O daemon tenta a atualização automática do Orquestrador Maestro ao iniciar. No perfil descartável ela falha e só deixa a linha `maestro automatic update failed` no log, sem afetar os testes.
- O job `desktop-e2e` faz parte do `quality-gate` desde que a suíte ficou estável na CI.

### Catálogo MCP local (#289)

O cenário `catálogo MCP local é consultado somente após clicar e não chama ferramenta`
registra um conector stdio descartável pela API, confirma que abrir Configurações
não iniciou o processo, clica em Testar catálogo e exige a contagem de uma ferramenta.
A fixture rejeita `tools/call`, responde ao ping e devolve `method not found` à
negociação `server/discover`, permitindo o fallback oficial para `initialize`.
Isso comprova consulta explícita sem execução de ferramenta; não é aceite de
conector externo, OAuth ou sessão gráfica pessoal.

# Consumo e auditoria — aceite #60 / #61

## Contrato de custo

O SDK fornece a tarifa versionada; o gateway e o ledger do Calango continuam donos da medição/persistência. Nenhuma tarifa comercial é embutida. `known` significa **custo calculado** com tokens medidos e tarifa configurada, não confirmação de cobrança; `estimated` usa contagem estimada; `unknown` é ausência de custo calculável, não zero. O Web e o Electron exibem USD com até seis casas decimais e não apresentam totais quando ainda não há dados ou a consulta falha. A API mantém os campos originais em micros de USD.

Antes de homologar com provider real:
1. PO aprova modo de cobrança (assinatura, pay-per-token, cache/descontos), modelo e conta dedicada, orçamento e versão da tarifa. Configuração: [config.md](SPECS/modules/config.md#price-table-60). Não usar tabela sintética em produção; sem tarifa compatível permanece unknown.
2. Registrar versão do daemon e da tabela, executar conversa curta em ambiente isolado, conferir tokens in/out na evidência sanitizada do provider e GET /v1/usage por agente/modelo, comparar micros com tarifa e fatura/dash de uso se disponível. Não registrar prompt, credencial, resposta privada, ID de conta externo ou headers. Se o preço não for conciliável, não afirmar cobrança real.
3. Validar unknown sem tabela, estimated com contagem estimada, known calculado e total após restart. Exemplo **sintético** de núcleo: 12 tokens × 3 USD micros + 7 × 15 = 141 micros (USD 0,000141). Tests de integração não gastam créditos.

## Matriz de auditoria

| Família | Eventos | Dados permitidos / garantia |
|---|---|---|
| Conector | connector.created, connector.grant_set, connector.grant_revoked, connector.deleted | IDs internos, transport/access, cascade; mesma transação |
| Aprovação | approval.requested, approval.auto_approved, approval.decided, approval.executed, approval.expired, approval.blocked, approval.reconciled | IDs internos, tipo, digest, decisão/resultado; não incluir alvo, argumentos, conteúdo de retorno; transição/recibo atômicos quando aplicável |
| Dispositivo | pairing_code.created, pairing_code.revoked, device.paired, device.revoked | escopo, plataforma, IDs internos; sem código/token |
| Cofre | vault.set, vault.reveal, vault.delete, vault.rewrap | nome do item (não conteúdo); auditoria antes da operação, não prova sucesso da operação |
| Resultado de aprovação | `approval_result.rotation_skipped` | ator `system`, ID interno da aprovação e motivo fixo `envelope_unreadable`. O daemon tenta registrar ao pular um envelope ilegível na inicialização; uma falha de auditoria é logada. Não inclui envelope nem chave. |
| Maestro | `maestro.version_switch` | ator `system`, alvo `maestro`, versões `from`/`to`, `auto` e `result` (`success`, `verify_failed` ou `rollback`). Falha de auditoria na troca/rollback desencadeia tentativa de restaurar os ponteiros; não garante registrar toda falha anterior da instalação. |
| Skills | `skill.import`, `skill.replace`, `skill.remove` | ator proprietário, alvo `skill:<id>`, nome, origem, hash, licença e confirmação. Reimportar conteúdo idêntico não gera evento. O registro é posterior à alteração da biblioteca, sem rollback se o append falhar; não é garantia transacional. Sem caminho de origem, descrição ou corpo como campos. |
| Terminal | `terminal.opened`, `terminal.closed` | ator dispositivo, alvo `terminal`, prefixo do ID de sessão, nome-base do shell e, quando calculável, diretório relativo. Fechamento acrescenta motivo e código de saída. Sem comandos, saída do terminal ou ambiente. O callback registra falhas no log, sem desfazer a operação. |
| Remoto | transporte #65 | aceite de ações remotas permanece pendente; pareamento e testes de loopback não comprovam entrega pelo transporte real. |

Fontes: `internal/store/connectors.go`, `internal/approvals/service.go`, `internal/devices/service.go`, `internal/vault/service.go`, `internal/maestro/manager.go`, `internal/skills/library.go`, `internal/pty/manager.go` e a ligação aos escritores duráveis em `cmd/calango/main.go`. Esta matriz inventaria eventos do log encadeado, não logs operacionais, métricas ou notificações de streaming. Campos de metadados como nome, licença ou diretório relativo podem conter texto escolhido pelo operador; sua presença não torna a exportação pública.

A cadeia SHA-256 e checkpoint são verificados no mesmo snapshot; sequência final, contagem e hash de cabeça devem coincidir. Isso detecta inconsistência e truncamento local; não é assinatura externa nem prova contra invasor capaz de reescrever banco e checkpoint. JSONL preserva checkpoint e fatos para verificação offline; CSV é para leitura e não prova truncamento de cauda. Exportação é autorizada no core, sem exposição pela sessão Web. Restringir os arquivos de exportação a operadores autorizados.

## Evidências e comandos

- `go test ./cmd/calango -run TestSkillLifecycleAuditSurvivesRestartWithExpectedMetadata -count=1` — importação, reimportação idempotente, substituição e remoção pela biblioteca configurada no daemon; reabertura de SQLite, exportação, cadeia e lista exata de campos de auditoria.
- `go test ./internal/audit ./internal/store ./internal/api -count=1`
- `go test ./internal/api -run TestNucleusProof -count=1` — prova via API e conector HTTP MCP de loopback, incluindo custo exato e exportação da cadeia após restart, aprovação e negativa; marcadores sintéticos não podem aparecer em JSONL/CSV.
- `npm run contracts:check`, `npm run test:renderer -w apps/desktop`, `npm run web:test`, `npm run ui:test`, `npm run quality`.

Ainda não homologado: tabela comercial aprovada, sessão real, comparação com cobrança do provider, transporte remoto, revisão humana. Não fechar #60/#61 por testes sintéticos.

### Recorte adicional: pareamento e revogação

`go test ./internal/api -run TestDeviceAuditLifecycleDoesNotExportCredentials -count=1` verifica eventos de pareamento e revogação pela API local, atores e fatos permitidos, ausência de eventos de sucesso duplicados em replay/revogação repetida e ausência de códigos, tokens e digests nas duas exportações. Não substitui o aceite de ações remotas após #65.

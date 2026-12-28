# Eventos de auditoria — matriz (issue #61)

Cada ação sensível grava um evento na cadeia de auditoria (`audit_log` + `audit_checkpoints`),
ligado ao hash anterior. O operador verifica com `GET /v1/audit/verify` e exporta em JSON Lines ou
CSV com `GET /v1/audit/export`. Fatos carregam nomes e identificadores; **valores de segredo nunca
entram** (o cofre audita `vault.set`/`vault.delete`/`vault.reveal`/`vault.rewrap` sem o valor).

## Matriz

| Área | Evento | Ator | Fatos (sem segredo) | Origem |
|---|---|---|---|---|
| Aprovações | `approval.requested` | agente/run | ação, digest | `internal/approvals` |
| | `approval.auto_approved` | sistema | regra, digest | `internal/approvals` |
| | `approval.decided` | dispositivo | decisão, digest, lembrar | `internal/approvals` |
| | `approval.executed` | sistema | recibo, efeito | `internal/approvals` |
| | `approval.expired` / `approval.blocked` / `approval.reconciled` | sistema | motivo | `internal/approvals` |
| | `approval_result.rotation_skipped` | sistema | motivo (envelope ilegível; sem conteúdo) | `cmd/calango` (rotação de resultados) |
| Conectores | `connector.created` / `connector.deleted` | dono | nome, transporte | `internal/store` |
| | `connector.grant_set` / `connector.grant_revoked` | dono | agente, conector, acesso | `internal/store` |
| Cofre | `vault.set` / `vault.delete` / `vault.reveal` / `vault.rewrap` | dono | nome (nunca o valor) | `internal/vault` |
| Dispositivos | `pairing_code.created` | dispositivo/dono | escopo | `internal/devices` |
| | `pairing_code.revoked` | sistema | motivo (`too_many_failures` ou `daemon_restart`) | `internal/devices` |
| | `device.paired` / `device.revoked` | dispositivo | dispositivo, plataforma | `internal/devices` |
| Tarefas | `task.created` / `task.updated` / `task.deleted` / `task.run_admitted` | dono/agente | revisão, estado, agente, origem, run | `internal/tasks` |
| Skills | `skill.import` / `skill.replace` / `skill.remove` | dono | id, origem | `internal/skills` |
| Terminal | `terminal.opened` / `terminal.closed` | dispositivo | sessão, shell, diretório relativo, motivo | `internal/pty` |
| Maestro | `maestro.version_switch` | dono | de/para, resultado | `internal/maestro` (os eventos `maestro.update_available`/`maestro.updated`/`maestro.update_failed` são eventos de hub/WebSocket, não entram na cadeia de auditoria) |
| Agentes | `agent.created` / `agent.replaced` / `agent.deleted` | dispositivo | nome, nº de providers | `internal/api` |
| Contas de provedor | `provider_account.created` / `provider_account.deleted` | dispositivo | tipo, rótulo | `internal/api` |
| Memória HTTP | `memory.created` / `memory.updated` / `memory.deleted` | dispositivo | escopo, tipo (criação/edição); nenhum na exclusão; nunca texto | `internal/memory` + `internal/store` |
| Rotinas HTTP | `routine.created` / `routine.updated` / `routine.deleted` | dispositivo | agente (criação/edição), pausada (edição); nenhum na exclusão; nunca prompt | `internal/routines` + `internal/store` |
| Autenticação | `auth.token_rotated` | dispositivo | — (o token nunca é gravado) | `internal/api` |

## Limites declarados

- No CRUD HTTP de memória (#363), a mutação, o evento e o checkpoint são persistidos numa
  única transação SQLite. Falha no evento/checkpoint reverte a mutação; o HTTP não
  responde sucesso sem essa gravação. A operação não inclui o texto da memória nos
  fatos. Chamadas internas de memória, inclusive o MCP e a purga, preservam o caminho
  anterior; essa garantia não se estende aos demais domínios da matriz.

- No CRUD HTTP de rotinas (#365), a mutação, o evento e o checkpoint são persistidos
  numa transação SQLite sob o mutex existente do serviço de rotinas. Falha no log ou
  checkpoint reverte a mutação, inclusive o histórico de ocorrências excluído por
  cascade, e o HTTP não responde sucesso. A garantia é de estado persistido, não de
  cancelamento de execuções já iniciadas. Não altera a lógica de execução, agendamento,
  retry, chamadas internas ou importação de templates, nem abrange outros domínios.

- Ações remotas entre nós ficam pendentes do transporte (issue #65) e não são registradas aqui.
- O evento carrega o identificador do dispositivo que agiu; para o token local, o identificador do
  nó. Não há dado pessoal além do nome de entidades criadas pelo próprio dono.
- Exportar não altera a cadeia; verificar informa a primeira quebra, se houver.

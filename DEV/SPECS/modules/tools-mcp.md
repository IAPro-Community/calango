# Module: tools-mcp

Phase 1 · Packages `internal/tools`, `internal/mcpgw` · Tables `connectors`, `agent_tools`

Source: ADR 0011 (P3). Ported from `backend/app/agents/mcp.py`, `services/mcp_connection.py` and `services/mcp_audit.py` in `vstorm-co/agenticos` at a4b0b3c; the MCP client comes from the official Go SDK where it covers the protocol.

## Goal
Agent tools via MCP, scoped per agent, with approval for anything that writes.

## Rules
- Connect an MCP server once (stdio or HTTP); each agent receives a subset of tools with `none`, `read` or `write` access.
- **Local MCP gateway**: on each turn, a secret URL that lists only that agent's tools. It is the only tool source for the harness.
- A `write` tool call goes through `approvals`.
- The MCP server's instructions (`instructions`) are passed on to the agent when the connection allows it.
- Calango's own tools also go through the gateway: `memory_save`, `next_steps`, `ask_person`, `routine_finish`, `task_update`.
- The node also exposes an **MCP server** so external Claude Code/Codex can talk to Calango (phase 4).
- A refusal by rule returns **what to do instead**, so the agent does not repeat the same call.

## Acceptance
- An agent without access to a tool does not see it in the list.
- A `write` tool without approval does not run.

## Status (F1-T12 / Q20, 2026-11-23)
- Built: `connectors` and `agent_tools` (migration 0013); `internal/tools` (register, list, delete, grants, catalog, remote calls; stdio with `PATH` and `HOME` only); `internal/mcpgw` (per-turn token, gateway at `/mcp`, read and write scopes, writes through approvals); built-in `memory_save` (agent-scoped, no approval; ADR 0018 amendment); Codex harness wiring (`internal/harness`); conversations open and release one endpoint per run; HTTP routes `/v1/connectors*` and `/v1/agents/{id}/tools*` (OpenAPI updated).
- Decision: the per-turn token goes in the environment variable `CALANGO_MCP_TOKEN`, not in the URL. See `DEV/ADR/0018-mcp-gateway-por-turno.md`.
- Not built: connector credentials; Calango's own tools other than `memory_save` (`next_steps`, `ask_person`, `routine_finish`, `task_update`); the MCP server for external clients (phase 4); the MCP server's `instructions`; a custom refusal for hidden tools; a cached tool list.
- Anthropic direct and other non-Codex providers ignore the gateway in V1.
- Codex 0.180.0 reaches the loopback gateway and honours the `mcp_servers` keys; checked with the real CLI against a local fake of the OpenAI API (ADR 0018, amendment of 2026-12-26). A run with a real account is still open and needs owner authorisation.

## Cadastro e diagnóstico na beta (#57)

- **stdio:** instale o executável no mesmo computador em que o daemon Calango roda. Envie o executável como comando e cada argumento em seu próprio item; o daemon não abre um shell. O processo MCP usa apenas `PATH` e `HOME` do daemon, que podem diferir dos de um terminal interativo.
- **HTTP:** informe o endpoint **MCP Streamable HTTP**, não a página de login, uma API REST genérica ou uma URL de SSE legado. Nesta beta não há configuração de credenciais ou OAuth no conector; não coloque tokens na URL ou nos argumentos e não desative a proteção do servidor. Para a homologação local, use um conector controlado em loopback.
- O cadastro salva a configuração sem conectar. Consulte `GET /v1/connectors/{id}/tools` para verificar o catálogo antes de conceder acesso ao agente. Em resposta a `connector_unavailable` (502), verifique o transporte, se o servidor está em execução e se o **nó** consegue alcançá-lo. A mesma resposta pode indicar conexão ou catálogo indisponível; ela não confirma a causa. Um catálogo vazio que responde 200 não é falha de conexão.

## Diagnostic boundary

Transport and protocol errors are returned as fixed categories (`connector unavailable` or `connector call failed; outcome may be unknown`). Raw upstream error bodies, endpoint URLs and command diagnostics are not forwarded by the tools service. Stdio stderr is discarded rather than inherited by the daemon. Successful tool content is still data returned to the authorized agent; this is not a general content-redaction or connector-credential storage implementation. Do not retry ambiguous writes automatically.

## Approval receipt lookup

A turn with a write grant can call `approval_result` with an existing approval ID. Owner, agent, action kind and the current connector write grant are checked; lookup never dispatches the connector and never creates a new approval.

The recorded payload is **delivered once** (policy approved for #57: single consumption, one hour retention and the Vault envelope). The gateway reads the row, decrypts and validates the envelope, and only then removes it conditionally by the same ciphertext and key version. Concurrent readers therefore never receive the same payload twice: the conditional delete is the single point of delivery. A later lookup answers that the result is not available anymore — already retrieved, expired or not retained — and tells the model not to repeat the action. The receipt (`GET /v1/approvals`) stays readable after the payload is consumed.

The payload of a completed write is sealed with the `internal/vault` envelope and stored in `approval_results` (migration 0017) in the same transaction as the approval receipt, its `approval.executed` audit entry and its `result` fact (`stored` or `unavailable`). The AAD and the wrapping key are bound to `owner`, `agent`, `run` and `approval`, so a ciphertext moved to another row or owner cannot be opened. Rows keep their `key_version`; startup rotation re-wraps healthy rows and skips unreadable envelopes, recording their approval IDs for audit without blocking startup. Results expire after one hour, are never returned after expiry and are deleted by the purge that runs at startup and once a minute while the daemon is up; the receipt stays readable. The retention limit of 256 KiB is measured on the **serialized payload**, which is what gets sealed and what `size_bytes` records; the raw content is only a cheap pre-check, so the two differ slightly (JSON adds escaping and structure). A payload over 256 KiB, an unsealed payload or a corrupt envelope completes the action with an explicit "result not available" answer — it never turns the completed effect into a failure and never triggers a retry. An envelope that cannot be decrypted is **not** deleted by the read: it stays until it expires, as approved.

Reading a result of another run is denied by default. Only an explicit `mcpgw.ResultAccess` policy can allow it; the denial happens before any read, so a denied lookup never consumes the payload. A write whose receipt cannot be committed stays fenced in-process and is reconciled as failed/unknown at startup, so a crash before or after the effect never causes an automatic retry.

Repeating the same normalized action in the same run returns the approval the run already holds instead of creating another one, so a retried tool call never produces a second external effect. The answer states that nothing was dispatched again and reports the receipt state — including that the payload was already delivered, when that is the case. Startup rotation of results is tolerant: an envelope that cannot be opened is skipped, logged by approval ID and audited, while healthy rows are re-wrapped, so one corrupt row never blocks the daemon. The retention limit is measured on the content before the result is serialized, so an oversized upstream payload is not copied again.

Concurrent approval waits are reference-counted per run. A run remains `waiting_approval` until the last active wait returns; a timeout ends that wait without removing its durable pending approval. No run status is restored from a terminal state.

### Entrega de resultados e revogação (#57)

A chamada original que aguarda o recibo e `approval_result` revalidam o grant de escrita antes de consumir um payload concluído. Se a revogação já for observável nessa fronteira, negam a entrega e preservam o resultado cifrado até recuperação autorizada ou expiração. Revogar não desfaz um efeito externo já iniciado. A checagem não é uma transação distribuída com o conector nem revoga bytes já entregues; a corrida entre a última checagem e o consumo permanece uma fronteira de admissão, não uma garantia de revogação instantânea.

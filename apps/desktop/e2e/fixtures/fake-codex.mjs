#!/usr/bin/env node
// Deterministic stand-in for the Codex CLI in the desktop E2E tests. It answers the
// two commands the daemon runs (internal/harness/codex.go) and never reaches a model:
//   codex login status         -> signed in unless the test sets its local marker
//   codex exec ... -o <file> - -> reads the prompt on stdin, writes a fixed reply
// The last prompt line with an "[e2e:...]" marker picks the behaviour, so each test
// uses its own conversation:
//   contains "[e2e:slow]" -> waits until it is killed (used to test cancellation)
//   contains "[e2e:fail]" -> exits non-zero to simulate a provider failure
//   contains "[e2e:tool]" -> calls the granted create_note tool through the turn's MCP
//                            endpoint, waits for the approval and reports the result
//   anything else         -> replies FAKE_REPLY
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const FAKE_REPLY = 'Resposta determinística do provider fake.';

const args = process.argv.slice(2);
const home = process.env.CODEX_HOME;
const signedOut = home !== undefined && existsSync(path.join(home, 'e2e-signed-out'));

if (args[0] === 'login' && args[1] === 'status') {
  if (signedOut && home !== undefined) {
    writeFileSync(path.join(home, 'e2e-saw-signed-out-status'), '');
    process.stderr.write('Not logged in\n');
    process.exit(1);
  }
  process.stdout.write('Logged in using ChatGPT (fake)\n');
  process.exit(0);
}

if (args[0] !== 'exec') {
  process.stderr.write(`fake codex: unsupported command ${args[0] ?? '(none)'}\n`);
  process.exit(2);
}

if (signedOut && home !== undefined) {
  writeFileSync(path.join(home, 'e2e-exec-while-signed-out'), '');
  process.exit(1);
}

const useJson = args.includes('--json');
const outPath = valueAfter('-o');
if (!useJson && outPath === undefined) {
  process.stderr.write('fake codex: -o or --json is required\n');
  process.exit(2);
}
function currentTurnPrompt(raw) {
  // Strip the prepended "Recent conversation history:" block so prior turns'
  // [e2e:*] markers do not hijack recovery/follow-up turns in the same thread.
  const marker = 'Recent conversation history:\n';
  const idx = raw.indexOf(marker);
  if (idx === -1) return raw;
  const afterHeader = raw.slice(idx + marker.length);
  const sep = afterHeader.indexOf('\n\n');
  if (sep === -1) return raw;
  return raw.slice(0, idx) + afterHeader.slice(sep + 2);
}

const prompt = readFileSync(0, 'utf8');
const lastLine =
  currentTurnPrompt(prompt)
    .split('\n')
    .findLast((line) => line.includes('[e2e:')) ?? '';

function emitReply(text) {
  if (useJson) {
    process.stdout.write(`${JSON.stringify({ type: 'thread.started', thread_id: 'e2e' })}\n`);
    process.stdout.write(
      `${JSON.stringify({ type: 'item.completed', item: { id: 'msg-1', type: 'agent_message', text } })}\n`,
    );
    process.stdout.write(
      `${JSON.stringify({ type: 'turn.completed', usage: { input_tokens: 7, output_tokens: 3 } })}\n`,
    );
    return;
  }
  if (outPath !== undefined) {
    writeFileSync(outPath, text);
  }
}

if (lastLine.includes('[e2e:slow]')) {
  // Stays busy until the daemon stops the run and kills this process.
  setInterval(() => {}, 1_000);
} else if (lastLine.includes('[e2e:fail]')) {
  process.stderr.write('fake codex: simulated provider failure\n');
  process.exit(1);
} else if (lastLine.includes('[e2e:tool]')) {
  const result = await callNoteTool();
  emitReply(`Ferramenta respondeu: ${result}`);
} else {
  emitReply(FAKE_REPLY);
}

function valueAfter(flag) {
  const i = args.indexOf(flag);
  return i === -1 ? undefined : args[i + 1];
}

// configValue reads `-c mcp_servers.calango.<key>="<value>"` overrides.
function configValue(key) {
  for (let i = 0; i < args.length - 1; i++) {
    if (args[i] === '-c' && args[i + 1].startsWith(`mcp_servers.calango.${key}=`)) {
      return JSON.parse(args[i + 1].slice(`mcp_servers.calango.${key}=`.length));
    }
  }
  return undefined;
}

async function callNoteTool() {
  const url = configValue('url');
  const tokenEnv = configValue('bearer_token_env_var');
  if (url === undefined || tokenEnv === undefined) {
    return 'sem endpoint MCP';
  }
  const headers = {
    'Content-Type': 'application/json',
    Accept: 'application/json, text/event-stream',
    Authorization: `Bearer ${process.env[tokenEnv]}`,
  };
  let id = 0;
  const rpc = async (method, params) => {
    const res = await fetch(url, {
      method: 'POST',
      headers,
      body: JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }),
    });
    const body = await res.json();
    if (body.error) {
      throw new Error(`${method}: ${body.error.message}`);
    }
    return body.result;
  };
  await rpc('initialize', {
    protocolVersion: '2025-06-18',
    capabilities: {},
    clientInfo: { name: 'fake-codex', version: '1' },
  });
  const { tools } = await rpc('tools/list', {});
  const tool = tools.find((t) => t.name.endsWith('__create_note'));
  if (tool === undefined) {
    return 'ferramenta create_note ausente';
  }
  // The real CLI (checked on 0.180.0) cancels a write tool in `exec` unless this server's calls are pre-approved.
  if (!tool.annotations?.readOnlyHint && configValue('default_tools_approval_mode') !== 'approve') {
    return 'MCP tool call cancelled: interactive approval is unavailable in exec mode';
  }
  const result = await rpc('tools/call', { name: tool.name, arguments: { text: 'nota do teste E2E' } });
  return result.content.map((c) => c.text).join(' ');
}

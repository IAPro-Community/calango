#!/usr/bin/env node
// Minimal stdio MCP server for the desktop E2E tests: one write tool, create_note,
// so the MCP gateway asks for an approval before it runs. Messages are newline
// delimited JSON-RPC, as the MCP stdio transport specifies.
import { appendFileSync } from 'node:fs';
import { createInterface } from 'node:readline';

// Optional per-test file: records actual tool invocations, not approval requests.
const effects = process.argv[2];

const tools = [
  {
    name: 'create_note',
    description: 'Save a note (E2E fixture).',
    inputSchema: { type: 'object', properties: { text: { type: 'string' } }, required: ['text'] },
    annotations: { readOnlyHint: false },
  },
];

function reply(id, result) {
  process.stdout.write(`${JSON.stringify({ jsonrpc: '2.0', id, result })}\n`);
}

for await (const line of createInterface({ input: process.stdin })) {
  if (line.trim() === '') {
    continue;
  }
  const msg = JSON.parse(line);
  if (msg.id === undefined) {
    continue; // notification
  }
  switch (msg.method) {
    case 'initialize':
      reply(msg.id, {
        protocolVersion: msg.params.protocolVersion,
        capabilities: { tools: {} },
        serverInfo: { name: 'e2e-notes', version: '1' },
      });
      break;
    case 'tools/list':
      reply(msg.id, { tools });
      break;
    case 'tools/call':
      if (effects) {
        appendFileSync(effects, `${msg.params.arguments?.text ?? ''}\n`);
      }
      reply(msg.id, { content: [{ type: 'text', text: `nota salva: ${msg.params.arguments?.text ?? ''}` }] });
      break;
    case 'ping':
      reply(msg.id, {});
      break;
    default:
      process.stdout.write(
        `${JSON.stringify({ jsonrpc: '2.0', id: msg.id, error: { code: -32601, message: 'method not found' } })}\n`,
      );
  }
}

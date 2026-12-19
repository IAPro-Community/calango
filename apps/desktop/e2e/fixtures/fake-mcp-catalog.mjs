// Local stdio MCP fixture for the Desktop catalog probe. No tool is implemented.
import { appendFileSync } from 'node:fs';
import { createInterface } from 'node:readline';

const audit = process.argv[2];
if (!audit) process.exit(2);
const record = (event) => appendFileSync(audit, `${event}\n`, { mode: 0o600 });
const reply = (id, result) => process.stdout.write(`${JSON.stringify({ jsonrpc: '2.0', id, result })}\n`);

record('spawn');
for await (const line of createInterface({ input: process.stdin })) {
  if (!line.trim()) continue;
  const { id, method, params } = JSON.parse(line);
  if (method === 'tools/call') {
    record('unexpected-tool-call');
    process.exit(2);
  }
  if (id === undefined) continue;
  if (method === 'server/discover') {
    // The Go SDK tries stateless discovery first. Signal that this fixture uses initialize.
    record('server/discover');
    process.stdout.write(
      `${JSON.stringify({ jsonrpc: '2.0', id, error: { code: -32601, message: 'method not found' } })}\n`,
    );
  } else if (method === 'initialize') {
    record('initialize');
    reply(id, {
      protocolVersion: params.protocolVersion,
      capabilities: { tools: {} },
      serverInfo: { name: 'e2e-catalog', version: '1' },
    });
  } else if (method === 'tools/list') {
    record('tools/list');
    reply(id, {
      tools: [
        {
          name: 'read_fixture',
          inputSchema: { type: 'object' },
          annotations: { readOnlyHint: true },
        },
      ],
    });
  } else {
    record('unexpected-method');
    process.exit(2);
  }
}

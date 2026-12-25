// Stand-in for the installed daemon in process-group regressions. It offers the same
// print-token contract and starts a long-lived descendant that inherits stdout/stderr,
// exactly the condition a Playwright/updater waiter must not mistake for a live child.
const { spawn } = require('node:child_process');
const http = require('node:http');
const { randomBytes } = require('node:crypto');

if (process.argv[2] === 'print-token') {
  process.stdout.write(`${randomBytes(32).toString('base64url')}\n`);
  process.exit(0);
}
const mode = process.env.CALANGO_TEST_STOP_MODE ?? 'default';
// `ignore-term` keeps both the leader and its descendant alive through SIGTERM, so only a
// SIGKILL can end the group. `child-ignores-term` lets the leader die on SIGTERM so the
// descendant outlives it; the group must still be swept after the leader is reaped.
const childIgnoresTerm = mode === 'ignore-term' || mode === 'child-ignores-term';
const leaf = spawn(
  process.execPath,
  [
    '-e',
    `const ignoreTerm = ${childIgnoresTerm}; if (ignoreTerm) process.on('SIGTERM', () => {}); setInterval(() => {}, 1000)`,
  ],
  { stdio: ['ignore', 'inherit', 'inherit'] },
);
process.stdout.write(`leaf=${leaf.pid}\n`);
if (mode === 'ignore-term') {
  process.on('SIGTERM', () => {
    process.stdout.write('ignoring SIGTERM\n');
  });
}
const port = Number(new URL(`http://${process.env.CALANGO_ADDR}`).port);
http
  .createServer((request, response) => {
    const healthy = request.url === '/healthz';
    response.writeHead(healthy ? 200 : 404);
    response.end(healthy ? '{"status":"ok"}' : '');
  })
  .listen(port, '127.0.0.1');
setInterval(() => {}, 1000);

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
const ignoreTerm = process.env.CALANGO_TEST_IGNORE_TERM === '1' ? '1' : '0';
const leaf = spawn(
  process.execPath,
  [
    '-e',
    `const ignoreTerm = ${ignoreTerm === '1'}; if (ignoreTerm) process.on('SIGTERM', () => {}); setInterval(() => {}, 1000)`,
  ],
  { stdio: ['ignore', 'inherit', 'inherit'] },
);
process.stdout.write(`leaf=${leaf.pid}\n`);
if (ignoreTerm === '1') {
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

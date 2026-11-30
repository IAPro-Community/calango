#!/usr/bin/env node

// Copy the built web client into the daemon package, so `go:embed` ships it in the binary
// (issue #204). Run after `npm run build -w apps/web`; `npm run web:build` does both.
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const from = path.join(root, 'apps/web/dist');
const to = path.join(root, 'internal/webui/assets');
const readme = path.join(to, 'README.md');

if (!existsSync(path.join(from, 'index.html'))) {
  console.error('apps/web/dist/index.html is missing; run `npm run build -w apps/web` first');
  process.exit(1);
}

mkdirSync(to, { recursive: true });
for (const entry of readdirSync(to)) {
  if (entry === 'README.md') continue;
  rmSync(path.join(to, entry), { recursive: true, force: true });
}
cpSync(from, to, { recursive: true });
// The README keeps the embed directory non-empty for a clean checkout.
if (!existsSync(readme)) {
  writeFileSync(readme, 'O build do cliente Web é copiado para esta pasta por `npm run web:build`.\n');
}
console.log(`web client copied to ${path.relative(root, to)}`);

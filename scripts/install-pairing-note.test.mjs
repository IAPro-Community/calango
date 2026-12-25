// O instalador só ensina `calango pairing-code` quando a imagem declara o comando.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';

const installer = readFileSync(new URL('../deploy/install.sh', import.meta.url), 'utf8');
const body = (name) => installer.match(new RegExp(`^${name}\\(\\) \\{[\\s\\S]*?\\n?\\}$`, 'm'))[0];

function note(docker) {
  const dir = mkdtempSync(path.join(tmpdir(), 'calango-nota-'));
  try {
    writeFileSync(path.join(dir, 'docker'), `#!/bin/sh\n${docker}\n`);
    chmodSync(path.join(dir, 'docker'), 0o755);
    const script = `set -eu\nsay() { printf '%s\\n' "$*"; }\n${body('pairing_note')}\nnote=$(pairing_note img@sha256:abc /opt/calango)\nprintf '%s' "$note"`;
    return execFileSync('sh', ['-c', script], {
      encoding: 'utf8',
      env: { ...process.env, PATH: `${dir}:${process.env.PATH}` },
    });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('imagem que declara o comando recebe a instrução', () => {
  const out = note('echo 1');
  assert.match(out, /-f \/opt\/calango\/docker-compose\.yml exec calango calango pairing-code --scope read/);
});

for (const [name, docker] of [
  ['sem o rótulo', 'echo ""'],
  ['com rótulo desconhecido', 'echo 0'],
  ['com falha do docker', 'echo 1; exit 1'],
]) {
  test(`imagem ${name} não recebe a instrução`, () => {
    const out = note(docker);
    assert.doesNotMatch(out, /exec calango/);
    assert.match(out, /atualize para uma versão que o inclua/);
  });
}

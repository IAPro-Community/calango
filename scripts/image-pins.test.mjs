import assert from 'node:assert/strict';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { findUnpinned, scanRepo } from './image-pins.mjs';

const D = `sha256:${'a'.repeat(64)}`;
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

test('o repositório inteiro usa bases com digest fixado', () => {
  const bad = scanRepo(root);
  assert.deepEqual(bad.map((b) => `${b.file}:${b.line} ${b.ref}`), []);
});

test('FROM só com tag falha; com digest passa', () => {
  assert.equal(findUnpinned('Dockerfile', 'FROM nginx:1.27-alpine').length, 1);
  assert.equal(findUnpinned('Dockerfile', `FROM nginx:1.27-alpine@${D}`).length, 0);
});

test('FROM de estágio anterior e scratch não precisam de digest', () => {
  const txt = `FROM golang:1.26@${D} AS build\nFROM build AS final\nFROM scratch`;
  assert.deepEqual(findUnpinned('deploy/Dockerfile.node', txt), []);
});

test('digest curto ou malformado não vale', () => {
  assert.equal(findUnpinned('Dockerfile', 'FROM nginx:1@sha256:abc').length, 1);
});

test('image: do compose exige digest, mas CALANGO_IMAGE (escolha do usuário) não', () => {
  assert.equal(findUnpinned('deploy/docker-compose.yml', '    image: caddy:2.10').length, 1);
  assert.equal(findUnpinned('deploy/docker-compose.yml', `    image: caddy:2.10@${D}`).length, 0);
  assert.equal(findUnpinned('deploy/docker-compose.yml', '    image: ${CALANGO_IMAGE:?defina}').length, 0);
  assert.equal(findUnpinned('deploy/install.sh', '    image: $IMAGE').length, 0);
});

test('base conhecida em script ou workflow, sem digest, falha', () => {
  assert.equal(findUnpinned('scripts/gate-web-tls.mjs', "const CADDY = 'caddy:2.10';").length, 1);
  assert.equal(findUnpinned('scripts/gate-web-tls.mjs', `const CADDY = 'caddy:2.10@${D}';`).length, 0);
  assert.equal(findUnpinned('.github/workflows/x.yml', '          IMAGES: ubuntu:24.04').length, 1);
  assert.equal(findUnpinned('scripts/test-linux-package.sh', 'images="${IMAGES:-debian:12 ubuntu:24.04}"').length, 2);
  assert.equal(findUnpinned('deploy/test/vps-node-e2e.sh', 'docker run -d --privileged docker:29-dind >/dev/null').length, 1);
});

test('comentários são ignorados', () => {
  assert.deepEqual(findUnpinned('Dockerfile', '# FROM nginx:1.27-alpine'), []);
});

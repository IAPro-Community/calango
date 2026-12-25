import { spawnSync } from 'node:child_process';
import assert from 'node:assert/strict';
import { chmod, cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { expectedLegalFiles, requiredLegalFiles, verifyPackage } from './verify-desktop-package.mjs';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

// fakePackage monta uma pasta resources como o electron-builder monta, a partir do repositório.
async function fakePackage(context) {
  const dir = await mkdtemp(path.join(os.tmpdir(), 'calango-pkg-'));
  context.after(() => rm(dir, { recursive: true, force: true }));
  const resources = path.join(dir, 'resources');
  await mkdir(path.join(resources, 'legal'), { recursive: true });
  await cp(path.join(repoRoot, 'LICENSE'), path.join(resources, 'legal', 'LICENSE'));
  await cp(path.join(repoRoot, 'NOTICE'), path.join(resources, 'legal', 'NOTICE'));
  await cp(path.join(repoRoot, 'third_party'), path.join(resources, 'legal', 'third_party'), { recursive: true });
  await mkdir(path.join(resources, 'bin'));
  await writeFile(path.join(resources, 'bin', 'calango'), '#!/bin/sh\n');
  await chmod(path.join(resources, 'bin', 'calango'), 0o755);
  return resources;
}

test('the repository has every legal file the packages must carry', async () => {
  const files = await expectedLegalFiles();
  for (const f of requiredLegalFiles) assert.ok(files.includes(f), f);
});

test('a complete package passes', async (context) => {
  const resources = await fakePackage(context);
  assert.deepEqual(await verifyPackage({ resources, platform: 'linux' }), []);
});

test('a package without the IAPro-SDK NOTICE fails', async (context) => {
  const resources = await fakePackage(context);
  await rm(path.join(resources, 'legal', 'third_party', 'iapro-sdk', 'NOTICE'));
  assert.deepEqual(await verifyPackage({ resources, platform: 'linux' }), [
    'ausente no pacote: legal/third_party/iapro-sdk/NOTICE',
  ]);
});

test('a package with a changed LICENSE or a missing daemon fails', async (context) => {
  const resources = await fakePackage(context);
  await writeFile(path.join(resources, 'legal', 'LICENSE'), 'outra licença\n');
  await rm(path.join(resources, 'bin', 'calango'));
  assert.deepEqual(await verifyPackage({ resources, platform: 'linux' }), [
    'diferente do repositório: legal/LICENSE',
    'ausente no pacote: bin/calango',
  ]);
});

test('a daemon without the executable bit fails outside Windows', async (context) => {
  const resources = await fakePackage(context);
  await chmod(path.join(resources, 'bin', 'calango'), 0o644);
  assert.deepEqual(await verifyPackage({ resources, platform: 'linux' }), [
    'daemon sem permissão de execução: bin/calango',
  ]);
});

test(
  'AppImage launcher preserves arguments and sandbox failure without a bypass',
  { skip: process.platform === 'win32' },
  async (context) => {
    const dir = await mkdtemp(path.join(os.tmpdir(), 'calango-apprun-'));
    context.after(() => rm(dir, { recursive: true, force: true }));
    const executable = path.join(dir, 'calango-desktop');
    await writeFile(executable, '#!/bin/sh\nfor arg do printf "%s\\\\0" "$arg"; done\nexit 42\n');
    await chmod(executable, 0o755);
    // Reproduce a machine without user namespaces. The launcher must not probe
    // and silently retry Chromium with --no-sandbox.
    await writeFile(path.join(dir, 'unshare'), '#!/bin/sh\nexit 1\n');
    await chmod(path.join(dir, 'unshare'), 0o755);
    for (const args of [[], ['a directory with spaces', '', '; literal argument']]) {
      const result = spawnSync(path.join(repoRoot, 'apps/desktop/scripts/AppRun'), args, {
        env: { APPDIR: dir, PATH: dir },
        encoding: 'utf8',
      });
      assert.equal(result.status, 42, result.stderr);
      assert.equal(result.stdout, args.length === 0 ? '' : `${args.join('\0')}\0`);
    }
  },
);

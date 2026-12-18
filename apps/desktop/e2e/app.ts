// Playwright fixture that starts the real desktop app and the real daemon on a
// throwaway profile: temporary HOME, XDG config and data dirs, a random vault key, a
// free loopback port and the fake Codex CLI first on PATH. Nothing touches the
// person's profile, keyring or a real provider.
import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { test as base, _electron as electron, type ElectronApplication, type Page } from '@playwright/test';
import { requireVirtualDisplay } from '../scripts/virtual-display';
import catalog from '../../../packages/i18n/messages.json' with { type: 'json' };

type MessageKey = keyof (typeof catalog)['en'];

const desktopRoot = path.resolve(__dirname, '..');
const repoRoot = path.resolve(desktopRoot, '..', '..');
export const fixturesDir = path.join(__dirname, 'fixtures');
export const FAKE_REPLY = 'Resposta determinística do provider fake.';

/** t returns the English interface text; the app runs with the en-US locale. */
export function t(key: MessageKey): string {
  return catalog.en[key];
}

export interface Desktop {
  app: ElectronApplication;
  page: Page;
  /** Values that must never reach the renderer or the logs. */
  secrets: { vaultKey: string };
  /** stdout and stderr of the Electron process, the daemon's included. */
  logs: () => string;
  /** api calls the daemon with the token the renderer received over IPC. */
  api: <T>(method: string, route: string, body?: unknown) => Promise<T>;
  /** daemonPid returns the pid of the daemon child, or undefined while there is none. */
  daemonPid: () => number | undefined;
}

async function freePort(): Promise<number> {
  const { promise, resolve, reject } = Promise.withResolvers<number>();
  const server = createServer();
  server.once('error', reject);
  server.listen(0, '127.0.0.1', () => {
    const address = server.address();
    server.close(() => resolve(typeof address === 'object' && address !== null ? address.port : 0));
  });
  return promise;
}

// Opt-in experiment only. Both arms launch through the same non-packaged Playwright loader.
function startupExperimentEntry(profile: string): string {
  const arm = process.env.CALANGO_STARTUP_ARM;
  if (arm === undefined) return desktopRoot;
  if (arm !== 'control' && arm !== 'eager') throw new Error('Invalid CALANGO_STARTUP_ARM');
  const wrapper = path.join(profile, 'startup-probe');
  const entry = path.join(desktopRoot, 'dist', 'main', 'index.js');
  const marker = path.join(profile, 'startup-phase');
  mkdirSync(wrapper, { mode: 0o700 });
  const packageMetadata = JSON.parse(readFileSync(path.join(desktopRoot, 'package.json'), 'utf8'));
  writeFileSync(path.join(wrapper, 'package.json'), JSON.stringify({ ...packageMetadata, main: 'main.cjs' }), {
    flag: 'wx',
    mode: 0o600,
  });
  writeFileSync(
    path.join(wrapper, 'main.cjs'),
    `'use strict';
const phase = value => require('node:fs').writeFileSync(${JSON.stringify(marker)}, value, {mode: 0o600});
phase('wrapper');
if (${JSON.stringify(arm)} === 'eager') {
  try {
    const { performance } = require('node:perf_hooks');
    if (typeof performance?.markResourceTiming !== 'function') throw new Error('missing API');
    new Headers();
  } catch {
    phase('eager-failed');
    throw new Error('CALANGO_STARTUP_EXPERIMENT eager initialization failed');
  }
}
phase('entry');
try {
  require('electron').app.setAppPath(${JSON.stringify(desktopRoot)});
  require(${JSON.stringify(entry)});
} catch (e) {
  phase('entry-failed');
  throw e;
}
`,
    { flag: 'wx', mode: 0o600 },
  );
  return wrapper;
}

export const test = base.extend<{ desktop: Desktop }>({
  // biome-ignore lint/correctness/noEmptyPattern: Playwright reads fixture dependencies from this parameter.
  desktop: async ({}, use, testInfo) => {
    const { display } = requireVirtualDisplay();
    const profile = mkdtempSync(path.join(tmpdir(), 'calango-e2e-'));
    const port = await freePort();
    const vaultKey = randomBytes(32).toString('base64');
    let output = '';

    const app = await electron
      .launch({
        args: [startupExperimentEntry(profile), '--lang=en-US', '--ozone-platform=x11'],
        cwd: desktopRoot,
        env: {
          PATH: `${path.join(fixturesDir, 'bin')}${path.delimiter}${process.env.PATH ?? ''}`,
          HOME: profile,
          XDG_CONFIG_HOME: path.join(profile, 'config'),
          XDG_DATA_HOME: path.join(profile, 'data'),
          XDG_CACHE_HOME: path.join(profile, 'cache'),
          CODEX_HOME: path.join(profile, 'codex'),
          CALANGO_ADDR: `127.0.0.1:${port}`,
          CALANGO_DATA_DIR: path.join(profile, 'calango'),
          CALANGO_VAULT_KEY: vaultKey,
          CALANGO_BIN: path.join(repoRoot, 'bin', 'calango'),
          LANG: 'en_US.UTF-8',
          DISPLAY: display,
          XDG_SESSION_TYPE: 'x11',
          ...(process.env.XAUTHORITY ? { XAUTHORITY: process.env.XAUTHORITY } : {}),
          ...(process.env.XDG_RUNTIME_DIR ? { XDG_RUNTIME_DIR: process.env.XDG_RUNTIME_DIR } : {}),
        },
      })
      .catch((error: unknown) => {
        if (process.env.CALANGO_STARTUP_ARM) {
          let phase: string;
          try {
            phase = readFileSync(path.join(profile, 'startup-phase'), 'utf8');
          } catch {
            phase = 'no-wrapper';
          }
          const allowed = ['wrapper', 'eager-failed', 'entry', 'entry-failed'] as const;
          process.stdout.write(`STARTUP_PROBE setup ${allowed.find((value) => value === phase) ?? 'no-wrapper'}\n`);
        }
        rmSync(profile, { recursive: true, force: true });
        throw error;
      });
    if (process.env.CALANGO_STARTUP_ARM) process.stdout.write('STARTUP_PROBE launch ok\n');
    const child = app.process();
    child.stdout?.on('data', (chunk: Buffer) => {
      output += chunk.toString();
    });
    child.stderr?.on('data', (chunk: Buffer) => {
      output += chunk.toString();
    });

    function reportCapture(): void {
      if (!process.env.CALANGO_STARTUP_ARM) return;
      const signature = output.includes('markResourceTiming')
        ? 'undici'
        : child.stdout && child.stderr && output.length > 0
          ? 'absent'
          : 'unobserved';
      process.stdout.write(`STARTUP_PROBE signature ${signature}\n`);
    }

    try {
      const isolated = await app.evaluate(({ app: main }, expectedDisplay) => {
        return (
          process.env.DISPLAY === expectedDisplay &&
          process.env.WAYLAND_DISPLAY === undefined &&
          main.commandLine.getSwitchValue('ozone-platform') === 'x11'
        );
      }, display);
      if (!isolated) throw new Error('O processo principal do Electron não confirmou o display virtual.');
    } catch (error) {
      try {
        await app.close();
      } finally {
        reportCapture();
        rmSync(profile, { recursive: true, force: true });
      }
      throw error;
    }
    if (process.env.CALANGO_STARTUP_ARM) process.stdout.write('STARTUP_PROBE x11 ok\n');
    // Traces and screenshots are kept only for failures; every value in them is fake.
    let page: Page;
    try {
      await app.context().tracing.start({ screenshots: true, snapshots: true });
      page = await app.firstWindow();
    } catch (error) {
      try {
        await app.close();
      } finally {
        reportCapture();
        rmSync(profile, { recursive: true, force: true });
      }
      throw error;
    }
    if (process.env.CALANGO_STARTUP_ARM) process.stdout.write('STARTUP_PROBE first-window ok\n');

    const desktop: Desktop = {
      app,
      page,
      secrets: { vaultKey },
      logs: () => output,
      api: async (method, route, body) => {
        const conn = await page.evaluate(() => window.calango.getConnection());
        const res = await fetch(`${conn.baseUrl}${route}`, {
          method,
          headers: { Authorization: `Bearer ${conn.token}`, 'Content-Type': 'application/json' },
          body: body === undefined ? undefined : JSON.stringify(body),
        });
        if (!res.ok) {
          throw new Error(`${method} ${route}: ${res.status} ${await res.text()}`);
        }
        return (res.status === 204 ? undefined : await res.json()) as never;
      },
      daemonPid: () => {
        try {
          const out = execFileSync('pgrep', ['-P', String(child.pid), '-x', 'calango'], { encoding: 'utf8' });
          const pid = Number(out.trim().split('\n')[0]);
          return Number.isInteger(pid) && pid > 0 ? pid : undefined;
        } catch {
          return undefined;
        }
      },
    };

    try {
      await use(desktop);
    } finally {
      try {
        const failed = testInfo.status !== testInfo.expectedStatus;

        if (failed) {
          await page
            .screenshot({ path: testInfo.outputPath('failure.png') })
            .then(() =>
              testInfo.attachments.push({
                name: 'screenshot',
                path: testInfo.outputPath('failure.png'),
                contentType: 'image/png',
              }),
            )
            .catch(() => {});
          await app.context().tracing.stop({ path: testInfo.outputPath('trace.zip') });
          await testInfo.attach('electron.log', { body: output, contentType: 'text/plain' });
        } else {
          await app.context().tracing.stop();
        }
      } finally {
        try {
          await app.close();
        } finally {
          reportCapture();
          rmSync(profile, { recursive: true, force: true });
        }
      }
    }
  },
});

export { expect } from '@playwright/test';

/**
 * onboard creates the first provider account and agent through the interface, as a
 * person would on a fresh install.
 */
export async function onboard(page: Page, agentName = 'Agente E2E'): Promise<void> {
  await page.getByRole('button', { name: t('navAgents'), exact: true }).click();
  const accountForm = page.locator('form').filter({ has: page.getByLabel(t('accountKind')) });
  await accountForm.getByLabel(t('accountKind')).selectOption('codex');
  await accountForm.getByRole('button', { name: t('accountCreate') }).click();
  await page.locator('.list li').filter({ hasText: 'codex/default' }).waitFor();

  const agentForm = page.locator('form').filter({ has: page.getByLabel(t('agentName')) });
  await agentForm.getByLabel(t('agentName')).fill(agentName);
  await agentForm.getByLabel(t('agentModel')).fill('gpt-fake');
  await agentForm.getByRole('button', { name: t('agentCreate') }).click();
  await page.locator('.list li').filter({ hasText: agentName }).waitFor();
}

/** startConversation opens a new conversation with the first agent. */
export async function startConversation(page: Page, title: string): Promise<void> {
  await page.getByRole('button', { name: t('navConversations'), exact: true }).click();
  await page.getByLabel(t('conversationTitleLabel')).fill(title);
  await page.getByRole('button', { name: t('actionNewConversation') }).click();
  await page.getByRole('button', { name: title }).waitFor();
}

/** send types a message in the open conversation and sends it. */
export async function send(page: Page, body: string): Promise<void> {
  await page.locator('.composer textarea').fill(body);
  await page
    .locator('.composer')
    .getByRole('button', { name: t('actionSend') })
    .click();
}

import { readFileSync, readlinkSync, statSync } from 'node:fs';
import path from 'node:path';

export function requireVirtualDisplay(env = process.env) {
  const display = env.DISPLAY;
  const match = /^:(\d{1,4})$/.exec(display ?? '');
  if (!display || !match || env.CALANGO_E2E_VIRTUAL_DISPLAY !== display || 'WAYLAND_DISPLAY' in env || !env.XDG_RUNTIME_DIR) {
    throw new Error('E2E cancelado: use npm run desktop:e2e para iniciar o Xvfb isolado.');
  }
  const number = Number(match[1]);
  const pid = readFileSync(`/tmp/.X${number}-lock`, 'utf8').trim();
  const runtime = statSync(env.XDG_RUNTIME_DIR);
  if (
    !/^\d+$/.test(pid) ||
    path.basename(readlinkSync(`/proc/${pid}/exe`)) !== 'Xvfb' ||
    !runtime.isDirectory() ||
    (runtime.mode & 0o777) !== 0o700 ||
    runtime.uid !== process.getuid?.()
  ) {
    throw new Error('E2E cancelado: o display não pertence ao Xvfb ou o runtime não é privado.');
  }
  // Dois servidores X ativos não podem usar o mesmo número. --strictPort impede
  // o Vite de escolher outra porta; Playwright nunca reutiliza um servidor alheio.
  return { display, port: 20000 + number };
}

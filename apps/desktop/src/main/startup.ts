import { constants } from 'node:fs';
import { mkdir, open, unlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

export function linuxAutostartCommand(
  executable: string,
  packaged: boolean,
  appPath: string,
  appImage: string | undefined,
): { executable: string; args: string[] } {
  // O binário do Electron fica em uma montagem temporária dentro de um AppImage.
  const launcher = packaged && appImage !== undefined && path.isAbsolute(appImage) ? appImage : executable;
  return { executable: launcher, args: packaged ? [] : [appPath] };
}

export function linuxAutostartFilePath(configHome: string | undefined, home: string): string {
  const base = configHome !== undefined && path.isAbsolute(configHome) ? configHome : path.join(home, '.config');
  return path.join(base, 'autostart', 'calango.desktop');
}

function linuxAutostartExec(executable: string, args: readonly string[]): string {
  const quote = (value: string): string => {
    // biome-ignore lint/suspicious/noControlCharactersInRegex: rejeitar caracteres de controle é uma proteção intencional do arquivo desktop.
    if (/[\u0000-\u001F\u007F]/.test(value)) {
      throw new Error('desktop command arguments cannot contain control characters');
    }
    const escaped = value
      .replaceAll('\\', '\\\\')
      .replaceAll('"', '\\"')
      .replaceAll('$', '\\$')
      .replaceAll('`', '\\`')
      .replaceAll('%', '%%');
    return `"${escaped}"`;
  };
  return [executable, ...args].map(quote).join(' ');
}

export function linuxAutostartEntry(executable: string, args: readonly string[]): string {
  const command = linuxAutostartExec(executable, args);
  return [
    '[Desktop Entry]',
    'Type=Application',
    'Name=Calango',
    `Exec=${command}`,
    'Terminal=false',
    'X-GNOME-Autostart-enabled=true',
    '',
  ].join('\n');
}

// Recognize this installation's managed, unconditional launcher. This is not
// a general Desktop Entry/Exec parser or proof that a desktop environment
// will actually start the app. Custom commands and conditional entries may
// still run but do not count as this app's managed autostart.
function matchesManagedEntry(content: string, expectedExec: string): boolean {
  const fields = new Map<string, string>();
  let inDesktopEntry = false;
  let seenDesktopEntry = false;

  for (const raw of content.split('\n')) {
    const line = raw.trim();
    if (line === '' || line.startsWith('#')) continue;
    if (line.startsWith('[') && line.endsWith(']')) {
      inDesktopEntry = line === '[Desktop Entry]';
      if (inDesktopEntry) {
        if (seenDesktopEntry) return false;
        seenDesktopEntry = true;
      }
      continue;
    }
    if (!inDesktopEntry) continue;
    const separator = line.indexOf('=');
    if (separator < 0) return false;
    const key = line.slice(0, separator).trim();
    if (key === '' || fields.has(key)) return false;
    fields.set(key, line.slice(separator + 1).trim());
  }

  return (
    seenDesktopEntry &&
    fields.get('Type') === 'Application' &&
    (fields.get('Name') ?? '') !== '' &&
    fields.get('Exec') === expectedExec &&
    (fields.get('Hidden') === undefined || fields.get('Hidden') === 'false') &&
    (fields.get('X-GNOME-Autostart-enabled') === undefined || fields.get('X-GNOME-Autostart-enabled') === 'true') &&
    (fields.get('DBusActivatable') === undefined || fields.get('DBusActivatable') === 'false') &&
    !fields.has('OnlyShowIn') &&
    !fields.has('NotShowIn') &&
    !fields.has('TryExec') &&
    !fields.has('AutostartCondition')
  );
}

export async function linuxAutostartEnabled(
  filePath: string,
  executable: string,
  args: readonly string[],
): Promise<boolean> {
  try {
    const file = await open(filePath, constants.O_RDONLY | constants.O_NONBLOCK);
    try {
      const limit = 64 * 1024;
      const stats = await file.stat();
      // An autostart entry is a small text file; don't wait on a pipe or read an unbounded file.
      if (!stats.isFile() || stats.size > limit) return false;
      const buffer = Buffer.alloc(limit + 1);
      let offset = 0;
      while (offset < buffer.length) {
        const { bytesRead } = await file.read(buffer, offset, buffer.length - offset, offset);
        if (bytesRead === 0) break;
        offset += bytesRead;
      }
      if (offset > limit) return false;

      return matchesManagedEntry(buffer.toString('utf8', 0, offset), linuxAutostartExec(executable, args));
    } finally {
      await file.close();
    }
  } catch (error) {
    if (isMissingFile(error)) return false;
    throw error;
  }
}

export async function setLinuxAutostart(
  filePath: string,
  enabled: boolean,
  executable: string,
  args: readonly string[],
): Promise<void> {
  if (!enabled) {
    try {
      await unlink(filePath);
    } catch (error) {
      if (!isMissingFile(error)) throw error;
    }
    return;
  }

  await mkdir(path.dirname(filePath), { recursive: true, mode: 0o700 });
  await writeFile(filePath, linuxAutostartEntry(executable, args), { encoding: 'utf8', mode: 0o600 });
}

function isMissingFile(error: unknown): boolean {
  return error instanceof Error && 'code' in error && error.code === 'ENOENT';
}

const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const { mkdtemp, readFile, rm, writeFile } = require('node:fs/promises');
const { test } = require('node:test');
const os = require('node:os');
const path = require('node:path');
const {
  linuxAutostartCommand,
  linuxAutostartEnabled,
  linuxAutostartEntry,
  linuxAutostartFilePath,
  setLinuxAutostart,
} = require('../dist/main/startup.js');

test('Linux autostart honors XDG_CONFIG_HOME and falls back for relative values', () => {
  // path.join usa o separador do sistema: o teste também roda na CI nativa Windows/macOS.
  assert.equal(
    linuxAutostartFilePath('/tmp/calango-config', '/home/tester'),
    path.join('/tmp/calango-config', 'autostart', 'calango.desktop'),
  );
  assert.equal(
    linuxAutostartFilePath('relative-config', '/home/tester'),
    path.join('/home/tester', '.config', 'autostart', 'calango.desktop'),
  );
});

test('Linux autostart writes a quoted entry and removes it when disabled', async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-autostart-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = linuxAutostartFilePath(path.join(home, 'config'), home);
  const executable = path.join(home, 'Electron App');
  const appPath = path.join(home, 'Calango 100% App');
  const entry = linuxAutostartEntry(executable, [appPath]);

  assert.match(entry, /Exec=".*Electron App" ".*Calango 100%% App"/);
  await setLinuxAutostart(filePath, true, executable, [appPath]);
  assert.equal(await linuxAutostartEnabled(filePath, executable, [appPath]), true);
  assert.equal(await readFile(filePath, 'utf8'), entry);

  await setLinuxAutostart(filePath, false, executable, [appPath]);
  assert.equal(await linuxAutostartEnabled(filePath, executable, [appPath]), false);
});

test('Linux AppImage autostart saves the persistent launcher instead of the temporary mount', async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-autostart-image-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = linuxAutostartFilePath(path.join(home, 'config'), home);
  const mountedExecutable = path.join(home, '.mount_calango', 'calango-desktop');
  const appPath = path.join(home, 'dist');
  const appImage = path.join(home, 'Calango 100%.AppImage');
  const command = linuxAutostartCommand(mountedExecutable, true, appPath, appImage);

  await setLinuxAutostart(filePath, true, command.executable, command.args);
  const entry = await readFile(filePath, 'utf8');
  assert.match(entry, /Exec=".*Calango 100%%\.AppImage"$/m);
  assert.doesNotMatch(entry, /\.mount_calango/);
  assert.equal(await linuxAutostartEnabled(filePath, command.executable, command.args), true);
  assert.equal(await linuxAutostartEnabled(filePath, mountedExecutable, []), false);
  assert.equal(await linuxAutostartEnabled(filePath, path.join(home, 'Moved.AppImage'), []), false);

  for (const candidate of [undefined, 'relative.AppImage']) {
    assert.deepEqual(linuxAutostartCommand(mountedExecutable, true, appPath, candidate), {
      executable: mountedExecutable,
      args: [],
    });
  }
  assert.deepEqual(linuxAutostartCommand(mountedExecutable, false, appPath, appImage), {
    executable: mountedExecutable,
    args: [appPath],
  });
});

test('Linux autostart respects Hidden in the main group and can re-enable', async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-hidden-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = path.join(home, 'calango.desktop');
  const executable = '/opt/Calango';
  const entry = linuxAutostartEntry(executable, []);
  await writeFile(filePath, (entry + 'Hidden = true\n[Desktop Action A]\nHidden=false\n').replaceAll('\n', '\r\n'));
  assert.equal(await linuxAutostartEnabled(filePath, executable, []), false);
  await setLinuxAutostart(filePath, true, executable, []);
  assert.equal(await linuxAutostartEnabled(filePath, executable, []), true);
  await writeFile(filePath, entry + '#Hidden=true\nHidden=false\n[Desktop Action A]\nHidden=true\n');
  assert.equal(await linuxAutostartEnabled(filePath, executable, []), true);
});

test('Linux autostart reports only the current unconditional managed launcher', async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-managed-entry-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = path.join(home, 'calango.desktop');
  const executable = path.join(home, 'Electron App');
  const args = [path.join(home, 'Calango 100% App')];
  const entry = linuxAutostartEntry(executable, args);
  const read = () => linuxAutostartEnabled(filePath, executable, args);

  assert.equal(await read(), false, 'missing file');
  await writeFile(filePath, entry);
  assert.equal(await read(), true);
  const customized = [
    '# comment',
    entry.replace('Name=Calango', 'Name=Customized\nName[pt_BR]=Personalizado'),
    '[Desktop Action A]',
    'Exec=ignored',
    '',
  ].join('\n');
  await writeFile(filePath, customized.replaceAll('\n', '\r\n'));
  assert.equal(await read(), true, 'harmless metadata, comments, CRLF and another group');
  await writeFile(filePath, entry.replace('X-GNOME-Autostart-enabled=true\n', '').replace('Exec=', 'Exec = '));
  assert.equal(await read(), true, 'default enabled flags and key/value spacing');

  for (const [name, content] of [
    ['empty', ''],
    ['no main group', entry.replace('[Desktop Entry]', '[Desktop Action A]')],
    ['no type', entry.replace('Type=Application\n', '')],
    ['link', entry.replace('Type=Application', 'Type=Link')],
    ['no name', entry.replace('Name=Calango\n', '')],
    ['no exec', entry.replace(/^Exec=.*\n/m, '')],
    ['different launcher', linuxAutostartEntry(path.join(home, 'Other'), args)],
    ['different args', linuxAutostartEntry(executable, [])],
    ['disabled GNOME entry', entry.replace('X-GNOME-Autostart-enabled=true', 'X-GNOME-Autostart-enabled=false')],
    ['malformed Hidden', entry + 'Hidden=maybe\n'],
    ['malformed GNOME flag', entry.replace('X-GNOME-Autostart-enabled=true', 'X-GNOME-Autostart-enabled=maybe')],
    ['false then true Hidden', entry + 'Hidden=false\nHidden=true\n'],
    ['conditional OnlyShowIn', entry + 'OnlyShowIn=GNOME;\n'],
    ['conditional NotShowIn', entry + 'NotShowIn=GNOME;\n'],
    ['conditional TryExec', entry + 'TryExec=/opt/Calango\n'],
    ['conditional AutostartCondition', entry + 'AutostartCondition=if-exists flag\n'],
    ['D-Bus activation', entry + 'DBusActivatable=true\n'],
    ['empty key', entry + '=bad\n'],
    ['duplicate unknown/main key', entry + 'Terminal=false\n'],
    ['duplicate type', entry + 'Type=Application\n'],
    ['duplicate exec', entry + entry.match(/^Exec=.*$/m)[0] + '\n'],
    ['duplicate flag', entry + 'X-GNOME-Autostart-enabled=true\n'],
    ['duplicate main group', entry + '[Desktop Entry]\n'],
  ]) {
    await writeFile(filePath, content);
    assert.equal(await read(), false, name);
  }
});

test('Linux autostart ignores entries that are too large', async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-large-entry-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = path.join(home, 'calango.desktop');
  await writeFile(filePath, Buffer.alloc(64 * 1024 + 1));
  assert.equal(await linuxAutostartEnabled(filePath, '/opt/Calango', []), false);
});

test('Linux autostart does not block on special files', { skip: process.platform !== 'linux' }, async (context) => {
  const home = await mkdtemp(path.join(os.tmpdir(), 'calango-special-entry-'));
  context.after(() => rm(home, { recursive: true, force: true }));
  const filePath = path.join(home, 'calango.desktop');
  execFileSync('mkfifo', [filePath]);
  assert.equal(await linuxAutostartEnabled(filePath, '/opt/Calango', []), false);
});

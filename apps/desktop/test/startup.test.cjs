const assert = require('node:assert/strict');
const { mkdtemp, readFile, rm } = require('node:fs/promises');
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
  assert.equal(await linuxAutostartEnabled(filePath), true);
  assert.equal(await readFile(filePath, 'utf8'), entry);

  await setLinuxAutostart(filePath, false, executable, [appPath]);
  assert.equal(await linuxAutostartEnabled(filePath), false);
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

'use strict';
const fs = require('node:fs');
const path = require('node:path');
const { app, BrowserWindow, protocol } = require('electron');
const target = 'app://calango/';
function report(stage, error) {
  const marker = JSON.stringify({
    stage,
    electron: process.versions.electron,
    node: process.versions.node,
    undici: /markResourceTiming/.test(String(error?.stack)),
    unexpected: error?.code === 'ERR_UNEXPECTED',
  });
  const dest = path.join(process.env.HOME, 'probe-result.json');
  const staging = `${dest}.tmp`;
  fs.writeFileSync(staging, marker, {
    mode: 0o600,
    flag: 'wx',
  });
  fs.renameSync(staging, dest);
  console.log(`CALANGO_PROBE ${marker}`);
}
protocol.registerSchemesAsPrivileged([
  {
    scheme: 'app',
    privileges: { standard: true, secure: true, supportFetchAPI: true },
  },
]);
app.whenReady().then(async () => {
  let stage = 'eager-headers';
  try {
    if (process.env.PROBE_ARM === 'warm') new Headers();
    stage = 'protocol/nav';
    let calls = 0;
    protocol.handle('app', async () => {
      calls += 1;
      return new Response('<!doctype html><button>Agents</button>', {
        headers: {
          'Content-Type': 'text/html',
          'Content-Security-Policy': "default-src 'none'",
        },
      });
    });
    const win = new BrowserWindow({
      show: false,
      webPreferences: {
        sandbox: true,
        nodeIntegration: false,
        contextIsolation: true,
      },
    });
    await win.loadURL(target);
    stage = 'DOM';
    const text = await win.webContents.executeJavaScript('document.querySelector("button")?.textContent');
    if (text !== 'Agents' || win.webContents.getURL() !== target || calls < 1) throw Error('UI_NOT_READY');
  } catch (error) {
    report(stage, error);
    if (!process.env.PWPROBE) app.exit(1);
    return;
  }
  report('ok');
  if (!process.env.PWPROBE) app.quit();
});

'use strict';
const { spawn } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { _electron: electron } = require('@playwright/test');
const executablePath = require('electron');
const args = [path.join(__dirname, 'main.cjs'), '--ozone-platform=x11'];
const allowed = ['PATH', 'DISPLAY', 'XAUTHORITY', 'LANG', 'LC_ALL', 'TZ'];
async function attempt(launcher, arm) {
  const profile = fs.mkdtempSync(path.join(os.tmpdir(), 'calango-probe-'));
  const marker = path.join(profile, 'probe-result.json');
  const env = Object.fromEntries(allowed.filter((k) => process.env[k]).map((k) => [k, process.env[k]]));
  Object.assign(env, {
    HOME: profile,
    XDG_CONFIG_HOME: path.join(profile, 'config'),
    XDG_DATA_HOME: path.join(profile, 'data'),
    XDG_CACHE_HOME: path.join(profile, 'cache'),
    PROBE_ARM: arm,
    XDG_SESSION_TYPE: 'x11',
  });
  let output = '';
  const append = (chunk) => {
    output = (output + chunk.toString()).slice(-65536);
  };
  const capture = (child) => {
    child.stdout?.on('data', append);
    child.stderr?.on('data', append);
  };
  function result(fallback) {
    let info = { stage: fallback };
    if (fs.existsSync(marker)) info = JSON.parse(fs.readFileSync(marker, 'utf8'));
    return {
      ...info,
      undici: !!info.undici || /markResourceTiming/.test(output),
      unexpected: !!info.unexpected || /ERR_UNEXPECTED/.test(output),
    };
  }
  try {
    if (launcher === 'direct') {
      return await new Promise((resolve, reject) => {
        const child = spawn(executablePath, args, { env });
        capture(child);
        let timedOut = false;
        const timer = setTimeout(() => {
          timedOut = true;
          child.kill('SIGKILL');
        }, 15000);
        child.once('error', (err) => {
          clearTimeout(timer);
          reject(err);
        });
        child.once('close', (code) => {
          clearTimeout(timer);
          try {
            const r = result(timedOut ? 'timeout/infra' : 'launcher');
            resolve({ ...r, ok: code === 0 && r.stage === 'ok' });
          } catch (error) {
            reject(error);
          }
        });
      });
    }
    let app;
    try {
      app = await electron.launch({
        executablePath,
        args,
        chromiumSandbox: true,
        env: { ...env, PWPROBE: 'yes' },
        timeout: 15000,
      });
      capture(app.process());
      const page = await app.firstWindow({ timeout: 8000 });
      await page.getByRole('button', { name: 'Agents', exact: true }).waitFor({ timeout: 5000 });
      for (let i = 0; i < 20 && !fs.existsSync(marker); i++) await new Promise((resolve) => setTimeout(resolve, 50));
      const r = result('DOM/marker');
      return { ...r, ok: page.url() === 'app://calango/' && r.stage === 'ok' };
    } catch (error) {
      return {
        ...result(error.name === 'TimeoutError' ? 'timeout/infra' : app ? 'DOM' : 'launcher'),
        ok: false,
      };
    } finally {
      if (app) await app.close();
    }
  } catch (error) {
    return { stage: 'launcher/cleanup', error: error.name, ok: false };
  } finally {
    fs.rmSync(profile, { recursive: true, force: true });
  }
}
async function run() {
  if (!process.env.DISPLAY) throw Error('Use isolated Xvfb');
  const count = Number(process.argv[2] || 4);
  if (!Number.isInteger(count) || count < 1 || count > 4) throw Error('count must be 1..4');
  const cells = {};
  let fails = 0;
  console.log(
    JSON.stringify({
      runnerNode: process.version,
      electron: require('electron/package.json').version,
      playwright: require('@playwright/test/package.json').version,
    }),
  );
  for (let i = 0; i < count; i++) {
    for (const launcher of ['direct', 'playwright']) {
      for (const arm of i % 2 ? ['warm', 'baseline'] : ['baseline', 'warm']) {
        const r = await attempt(launcher, arm);
        console.log(JSON.stringify({ iteration: i, launcher, arm, ...r }));
        const key = `${launcher}/${arm}`;
        cells[key] ??= { pass: 0, fail: 0 };
        const cell = cells[key];
        if (r.ok) cell.pass++;
        else {
          cell.fail++;
          fails++;
        }
      }
    }
  }
  console.log(JSON.stringify({ cells }));
  process.exitCode = Number(fails > 0);
}
run().catch((error) => {
  console.error(error.name);
  process.exitCode = 1;
});

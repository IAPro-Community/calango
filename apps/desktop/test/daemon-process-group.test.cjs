const assert = require('node:assert/strict');
const net = require('node:net');
const path = require('node:path');
const { test } = require('node:test');
const { setTimeout: delay } = require('node:timers/promises');
const { PassThrough } = require('node:stream');
const { Daemon, readToken } = require('../dist/main/daemon.js');

const canSignalProcessGroups = process.platform !== 'win32';
const daemonFixture = path.join(__dirname, 'fixtures', 'daemon-stdio-holder');
const daemonIgnoreTermFixture = path.join(__dirname, 'fixtures', 'daemon-stdio-holder-ignore-term');
const daemonChildIgnoresTermFixture = path.join(__dirname, 'fixtures', 'daemon-stdio-holder-child-ignores-term');

function isAlive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    if (error.code === 'ESRCH') return false;
    throw error;
  }
}

async function waitGone(pid, deadlineMs = 5_000) {
  const deadline = Date.now() + deadlineMs;
  while (Date.now() < deadline) {
    if (!isAlive(pid)) return true;
    await delay(25);
  }
  return false;
}

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const { port } = server.address();
  await new Promise((resolve) => server.close(resolve));
  return port;
}

test(
  'Daemon.stop terminates descendants that hold the daemon stdout pipe open',
  { skip: !canSignalProcessGroups },
  async (context) => {
    assert.match(await readToken(daemonFixture), /^[A-Za-z0-9_-]{32,}$/);
    const output = new PassThrough({ autoDestroy: true });
    const daemon = new Daemon({
      binary: daemonFixture,
      addr: `127.0.0.1:${await freePort()}`,
      onState: () => {},
      output,
    });
    let leaf;
    output.on('data', (chunk) => {
      for (const match of chunk.toString().matchAll(/leaf=(\d+)/g)) {
        leaf = Number(match[1]);
      }
    });
    context.after(async () => {
      await daemon.stop();
      if (leaf !== undefined && isAlive(leaf)) process.kill(leaf, 'SIGKILL');
    });
    const started = daemon.start();
    const deadline = Date.now() + 10_000;
    while (!leaf && Date.now() < deadline) await delay(25);
    await started;
    assert.ok(leaf, 'the daemon fixture did not report its inherited-stdio descendant');
    assert.ok(isAlive(leaf), 'the descendant was not alive before Stop');
    const stopped = daemon.stop();
    assert.ok(await waitGone(leaf), 'descendant survived Daemon.stop');
    assert.equal(await Promise.race([stopped.then(() => true), delay(5_000).then(() => false)]), true);
  },
);

test(
  'Daemon.stop escalates to SIGKILL when the daemon ignores SIGTERM',
  { skip: !canSignalProcessGroups },
  async (context) => {
    const output = new PassThrough({ autoDestroy: true });
    const daemon = new Daemon({
      binary: daemonIgnoreTermFixture,
      addr: `127.0.0.1:${await freePort()}`,
      onState: () => {},
      output,
    });
    const leaf = new Promise((resolve) => {
      output.on('data', (chunk) => {
        const hit = chunk.toString().match(/leaf=(\d+)/);
        if (hit) resolve(Number(hit[1]));
      });
    });
    context.after(async () => {
      await daemon.stop();
    });
    await daemon.start();
    const descendant = await Promise.race([leaf, delay(10_000).then(() => null)]);
    assert.ok(descendant, 'the daemon fixture did not report its inherited-stdio descendant');
    assert.ok(isAlive(descendant), 'the descendant was not alive before Stop');
    const began = Date.now();
    await daemon.stop();
    const elapsed = Date.now() - began;
    assert.ok(await waitGone(descendant), 'the daemon group survived SIGTERM');
    assert.ok(elapsed < 9_000, `stop took ${elapsed}ms without escalating`);
  },
);

test(
  'Daemon.stop sweeps a SIGTERM-ignoring descendant after the leader exits',
  { skip: !canSignalProcessGroups },
  async (context) => {
    const output = new PassThrough({ autoDestroy: true });
    const daemon = new Daemon({
      binary: daemonChildIgnoresTermFixture,
      addr: `127.0.0.1:${await freePort()}`,
      onState: () => {},
      output,
    });
    const leaf = new Promise((resolve) => {
      output.on('data', (chunk) => {
        const hit = chunk.toString().match(/leaf=(\d+)/);
        if (hit) resolve(Number(hit[1]));
      });
    });
    context.after(async () => {
      await daemon.stop();
    });
    await daemon.start();
    const descendant = await Promise.race([leaf, delay(10_000).then(() => null)]);
    assert.ok(descendant, 'the daemon fixture did not report its inherited-stdio descendant');
    await daemon.stop();
    // The leader died on SIGTERM; the descendant held the pipe and must not survive.
    assert.ok(await waitGone(descendant), 'a descendant outlived Daemon.stop after its leader exited');
  },
);

test(
  'Daemon.stop resolves within the deadline even when no exit event arrives',
  { skip: !canSignalProcessGroups },
  async () => {
    // A child that was never observed alive (no exit/close/error) must not block Quit:
    // the deadline is the last line of defense for the whole shutdown path.
    const daemon = new Daemon({
      binary: daemonFixture,
      addr: `127.0.0.1:${await freePort()}`,
      onState: () => {},
      output: new PassThrough({ autoDestroy: true }),
    });
    daemon.child = {
      pid: 2_147_480_000,
      exitCode: null,
      signalCode: null,
      once: () => {},
      kill: () => true,
    };
    const began = Date.now();
    await daemon.stop();
    const elapsed = Date.now() - began;
    assert.ok(elapsed < 9_000, `stop waited ${elapsed}ms for an event that never comes`);
  },
);

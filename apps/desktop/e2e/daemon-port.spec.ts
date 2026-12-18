import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { leaseDaemonPort } from './daemon-port';

test('fixture excludes leased and ephemeral terminal daemon ports', async () => {
  const scope = mkdtempSync(path.join(tmpdir(), 'calango-e2e-port-test-'));
  try {
    const first = await leaseDaemonPort(scope, '30000 30001', async (port) => port !== 30002);
    try {
      expect(first.port).toBe(30003);
      const second = await leaseDaemonPort(scope, '30000 30002', async () => true);
      try {
        expect(second.port).toBe(30004);
      } finally {
        second.release();
      }
    } finally {
      first.release();
    }
    const next = await leaseDaemonPort(scope, '30000 30002', async () => true);
    try {
      expect(next.port).toBe(30003);
    } finally {
      next.release();
    }
    await expect(leaseDaemonPort(scope, '30000 30063', async () => true)).rejects.toThrow('No dedicated');
  } finally {
    rmSync(scope, { recursive: true });
  }
});

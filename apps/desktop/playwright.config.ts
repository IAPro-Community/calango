import { defineConfig } from '@playwright/test';
import { requireVirtualDisplay } from './scripts/virtual-display';

const { port } = requireVirtualDisplay();

// Desktop E2E (issue #119). Run `npm run desktop:build` first: the tests start
// dist/ and bin/calango. Failures keep a trace, a screenshot and the Electron log.
export default defineConfig({
  testDir: './e2e',
  outputDir: './e2e-results',
  fullyParallel: false,
  workers: 1,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI ? [['list'], ['html', { open: 'never', outputFolder: 'e2e-report' }]] : 'list',
  forbidOnly: !!process.env.CI,
  use: { baseURL: `http://127.0.0.1:${port}` },
  webServer: {
    command: `npm exec -- vite --host 127.0.0.1 --port ${port} --strictPort`,
    url: `http://127.0.0.1:${port}/catalog.html`,
    reuseExistingServer: false,
  },
});

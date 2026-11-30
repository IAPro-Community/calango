import { defineConfig } from '@playwright/test';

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
  // Servidor do catálogo para o teste visual. Porta dedicada (5199): a 5173 fica
  // reservada ao servidor de desenvolvimento que o STYLEGUIDE manda abrir para
  // navegar no catálogo, e o Playwright recusaria a porta ocupada, derrubando o
  // desktop:e2e inteiro em vez de só o teste do catálogo.
  webServer: {
    command: 'npm exec -- vite --host 127.0.0.1 --port 5199 --strictPort',
    url: 'http://127.0.0.1:5199/catalog.html',
    reuseExistingServer: false,
  },
});

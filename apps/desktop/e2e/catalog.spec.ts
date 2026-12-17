import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';

const baseline = JSON.parse(readFileSync(path.join(__dirname, 'visual-baseline.json'), 'utf8')) as {
  status: 'capture' | 'approved';
  reviewedBy: string;
  evidence: string;
};

test('catálogo: dark e solar, captura ou baseline visual aprovada', async ({ browser, baseURL }, testInfo) => {
  expect(['capture', 'approved']).toContain(baseline.status);
  if (baseline.status === 'approved') {
    expect(baseline.reviewedBy.trim()).not.toBe('');
    expect(baseline.evidence.trim()).not.toBe('');
  }
  const context = await browser.newContext({
    baseURL,
    locale: 'pt-BR',
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    reducedMotion: 'reduce',
  });
  try {
    const page = await context.newPage();
    await page.goto('/catalog.html');
    await expect(page.getByRole('heading', { name: 'Calango UI kit' })).toBeVisible();
    for (const theme of ['dark', 'light'] as const) {
      if (theme === 'light') await page.getByRole('button', { name: 'Tema: escuro' }).click();
      await expect(page.locator(`[data-theme="${theme}"]`)).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      const name = `catalog-${theme}.png`;
      await page.screenshot({ path: testInfo.outputPath(name), fullPage: true, animations: 'disabled' });
      if (baseline.status === 'approved' && process.platform === 'linux') {
        // O mesmo template que o toHaveScreenshot usa para a comparação; sem o
        // kind explícito a checagem apontaria para um caminho diferente do
        // arquivo realmente comparado.
        const snapshot = testInfo.snapshotPath(name, { kind: 'screenshot' });
        expect(existsSync(snapshot), `Baseline aprovada ausente: ${snapshot}`).toBe(true);
        await expect(page).toHaveScreenshot(name, {
          fullPage: true,
          animations: 'disabled',
          maxDiffPixelRatio: 0.005,
        });
      }
    }
  } finally {
    await context.close();
  }
});

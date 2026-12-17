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

test('catálogo: navegação por teclado e foco visível em dark e solar', async ({ baseURL, page }) => {
  await page.goto(new URL('/catalog.html', baseURL ?? 'http://127.0.0.1:5199').href);
  const theme = page.getByRole('button', { name: /^Tema:/ });
  const buttons = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Button', exact: true }) });
  const html = page.locator('html');
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await page.keyboard.press('Tab');
  await expect(theme).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(html).toHaveAttribute('data-theme', 'light');

  for (const expectedTheme of ['light', 'dark']) {
    await expect(html).toHaveAttribute('data-theme', expectedTheme);
    for (const name of ['Aprovar ação', 'Novo agente', 'Ver detalhes', 'Recusar / Parar']) {
      await page.keyboard.press('Tab');
      const button = buttons.getByRole('button', { name, exact: true });
      await expect(button).toBeFocused();
      await expect(button).toHaveCSS('outline-style', 'solid');
      await expect(button).toHaveCSS('outline-width', '2px');
    }
    await expect(buttons.getByRole('button', { name: 'Desabilitado' })).toBeDisabled();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('button', { name: 'Conversas', exact: true })).toBeFocused();
    if (expectedTheme === 'light') {
      for (let i = 0; i < 5; i++) await page.keyboard.press('Shift+Tab');
      await expect(theme).toBeFocused();
      await page.keyboard.press('Space');
    }
  }
});

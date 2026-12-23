import { expect, onboard, t, test } from './app';

test('browser: setas, Home e End mudam foco e aba ativa sem navegar na rede', async ({ desktop }) => {
  const { page } = desktop;
  await onboard(page);
  await page.getByRole('button', { name: t('navBrowser'), exact: true }).click();

  const newTab = page.getByRole('button', { name: t('browserNewTab'), exact: true });
  const tabs = page.getByRole('tablist', { name: t('browserTabs') }).getByRole('tab');
  for (let count = 1; count <= 3; count++) {
    await newTab.click();
    await expect(tabs).toHaveCount(count);
  }

  const check = async (index: number) => {
    await expect(tabs.nth(index)).toBeFocused();
    await expect(tabs.nth(index)).toHaveAttribute('aria-selected', 'true');
    await expect(tabs.nth(index)).toHaveAttribute('tabindex', '0');
    await expect(tabs.and(page.locator('[tabindex="-1"]'))).toHaveCount(2);
  };

  await tabs.nth(2).focus();
  await check(2);
  await page.keyboard.press('ArrowRight');
  await check(0);
  await page.keyboard.press('ArrowLeft');
  await check(2);
  await page.keyboard.press('Home');
  await check(0);
  await page.keyboard.press('ArrowRight');
  await check(1);
  await page.keyboard.press('End');
  await check(2);
  await page.keyboard.press('Tab');
  await expect(page.getByRole('button', { name: new RegExp(t('browserCloseTab')) }).nth(2)).toBeFocused();
});

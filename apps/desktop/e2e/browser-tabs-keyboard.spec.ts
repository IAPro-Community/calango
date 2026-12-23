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
  // Both keys in one renderer turn: main hasn't emitted the new selection when we go back.
  // listTabs runs after both IPC requests and observes the actual main-process selection.
  const finalSelection = await page.evaluate(async () => {
    const owner = document.querySelector<HTMLSelectElement>('.browser-agent select')?.value;
    if (!owner) throw new Error('missing browser owner');
    for (const key of ['ArrowRight', 'ArrowLeft']) {
      document.activeElement?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
    }
    const snapshot = await window.calango.browser.listTabs(owner);
    return snapshot.findIndex((tab) => tab.active);
  });
  expect(finalSelection).toBe(2);
  await check(2);
  await page.keyboard.press('Tab');
  await expect(page.getByRole('button', { name: new RegExp(t('browserCloseTab')) }).nth(2)).toBeFocused();
});

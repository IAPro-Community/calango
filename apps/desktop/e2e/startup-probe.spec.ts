import { t, test } from './app';

test('experimental startup reaches the Agents navigation', async ({ desktop }) => {
  await desktop.page.getByRole('button', { name: t('navAgents'), exact: true }).click({ timeout: 15_000 });
  process.stdout.write('STARTUP_PROBE ui ready\n');
});

test.skip(() => !process.env.CALANGO_STARTUP_ARM, 'Only for the opt-in startup comparison');

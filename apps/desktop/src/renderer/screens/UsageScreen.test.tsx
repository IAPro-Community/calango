import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { UsageRow } from '@calango/sdk-ts';
import { describe, expect, it } from 'vitest';
import { aUsageRow, fakeClient, tr } from '../test/fakes';
import { UsageScreen } from './UsageScreen';

const t = tr('en');

describe('UsageScreen', () => {
  it('mostra vazio quando não há consumo', async () => {
    render(<UsageScreen client={fakeClient({ getUsage: async () => [] })} t={t} />);
    expect(await screen.findByText(t('usageEmpty'))).toBeInTheDocument();
  });

  it('mostra a tabela com cabeçalhos e valores', async () => {
    render(
      <UsageScreen
        client={fakeClient({
          getUsage: async () => [aUsageRow(), aUsageRow({ key: '', tokens_in: 3, tokens_out: 1 })],
        })}
        t={t}
      />,
    );
    const table = await screen.findByRole('table');
    for (const key of ['usageKey', 'usageTokensIn', 'usageTokensOut', 'usageCostKnown'] as const) {
      expect(screen.getByRole('columnheader', { name: t(key) })).toBeInTheDocument();
    }
    const rows = screen.getAllByRole('row');
    expect(rows).toHaveLength(3);
    expect(rows[1]).toHaveTextContent('Ana');
    expect(rows[1]).toHaveTextContent('120');
    expect(rows[2]).toHaveTextContent('—');
    expect(table).toBeVisible();
  });

  it('mostra custos em dólar e dá nome à tabela', async () => {
    // O App define lang com o idioma da interface; o formato da moeda segue esse idioma.
    document.documentElement.lang = 'en';
    render(
      <UsageScreen
        client={fakeClient({
          getUsage: async () => [aUsageRow({ cost_known_micros: 12_345, cost_estimated_micros: 2_500_000 })],
        })}
        t={t}
      />,
    );
    const table = await screen.findByRole('table', { name: `${t('navUsage')} · ${t('usageGroupAgent')}` });
    expect(table).toHaveTextContent('$0.012345');
    expect(table).toHaveTextContent('$2.50');
  });

  it('consulta pelo agrupamento e pelo período escolhidos', async () => {
    const user = userEvent.setup();
    const client = fakeClient({ getUsage: async () => [] });
    render(<UsageScreen client={client} t={t} />);
    await screen.findByText(t('usageEmpty'));
    expect(client.getUsage).toHaveBeenLastCalledWith({ groupBy: 'agent', from: undefined, to: undefined });

    await user.selectOptions(screen.getByLabelText(t('usageGroupBy')), 'model');
    await waitFor(() =>
      expect(client.getUsage).toHaveBeenLastCalledWith(expect.objectContaining({ groupBy: 'model' })),
    );

    await user.type(screen.getByLabelText(t('usageFrom')), '2026-11-01');
    await waitFor(() =>
      expect(client.getUsage).toHaveBeenLastCalledWith(
        expect.objectContaining({ from: new Date('2026-11-01T00:00:00').toISOString() }),
      ),
    );
  });

  it.each([
    ['2026-11-30', '2026-12-01'],
    ['2026-12-31', '2027-01-01'],
    // In America/New_York, these spring and fall days span 23 and 25 hours.
    ['2026-03-08', '2026-03-09'],
    ['2026-11-01', '2026-11-02'],
  ])('inclui todo o dia %s quando De e Até são iguais', async (day, nextDay) => {
    const user = userEvent.setup();
    const client = fakeClient({ getUsage: async () => [] });
    render(<UsageScreen client={client} t={t} />);
    await screen.findByText(t('usageEmpty'));

    await user.type(screen.getByLabelText(t('usageFrom')), day);
    const end = screen.getByLabelText(t('usageTo'));
    await user.type(end, day);
    const from = new Date(`${day}T00:00:00`).toISOString();
    await waitFor(() =>
      expect(client.getUsage).toHaveBeenLastCalledWith({
        groupBy: 'agent',
        from,
        to: new Date(`${nextDay}T00:00:00`).toISOString(),
      }),
    );

    await user.clear(end);
    await waitFor(() => expect(client.getUsage).toHaveBeenLastCalledWith({ groupBy: 'agent', from, to: undefined }));
  });

  it('mostra o erro de carregamento', async () => {
    render(
      <UsageScreen client={fakeClient({ getUsage: async () => Promise.reject(new Error('sem ledger')) })} t={t} />,
    );
    expect(await screen.findByText('sem ledger')).toBeInTheDocument();
    expect(screen.queryByText(t('usageTokensTotal'))).not.toBeInTheDocument();
  });

  it('anuncia aria-busy enquanto carrega e limpa ao receber os dados', async () => {
    let rows: UsageRow[] | null = null;
    let finish: () => void = () => {};
    const waiting = new Promise<UsageRow[]>((resolve) => {
      finish = () => resolve(rows ?? []);
    });
    const client = fakeClient({
      getUsage: () => (rows === null ? waiting : Promise.resolve(rows)),
    });
    const { container, rerender } = render(<UsageScreen client={client} t={t} />);
    const section = container.querySelector('section');
    expect(section).toHaveAttribute('aria-busy', 'true');
    rows = [];
    finish();
    rerender(<UsageScreen client={client} t={t} />);
    expect(await screen.findByText(t('usageEmpty'))).toBeInTheDocument();
    expect(section).toHaveAttribute('aria-busy', 'false');
  });
});

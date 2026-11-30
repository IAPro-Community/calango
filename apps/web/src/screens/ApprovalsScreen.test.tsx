import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { ApprovalsScreen } from './ApprovalsScreen';
import { createFakeApi } from '../test/fakeApi';
import { t } from '../test/i18n';
import { renderWithProviders } from '../test/render';
import { primeSession } from '../test/session';

const approval = {
  id: 'approval-1',
  run_id: 'run-1',
  agent_id: 'agent-1',
  action: 'connector.write',
  target: 'repo:calango',
  args: { path: 'README.md', token: '[redacted]' },
  status: 'pending' as const,
};

describe('ApprovalsScreen', () => {
  it('mostra ação, alvo e argumentos sanitizados antes da decisão', async () => {
    const api = createFakeApi({ approvals: [approval] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByText('connector.write')).toBeInTheDocument();
    expect(screen.getByText(/repo:calango/)).toBeInTheDocument();
    expect(screen.getByText(/"path":"README.md"/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('actionApprove') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('actionDeny') })).toBeInTheDocument();
  });

  it('separa decisão de execução e mostra o recibo com o estado', async () => {
    const api = createFakeApi({ approvals: [approval] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: t('actionApprove') }));

    const receipt = await screen.findByRole('status');
    expect(receipt).toHaveTextContent(t('webApprovalReceipt'));
    expect(receipt).toHaveTextContent(t('webApprovalStatusApproved'));
    await waitFor(() => expect(api.state.approvals[0].status).toBe('approved'));
    // O recibo não afirma execução concluída.
    expect(receipt).not.toHaveTextContent('completed');
  });

  it('mostra o estado vazio sem decisões', async () => {
    const api = createFakeApi({ approvals: [] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByText(t('approvalEmpty'))).toBeInTheDocument();
    expect(screen.getByText(t('webApprovalsDecidedEmpty'))).toBeInTheDocument();
  });

  it('explica falha ao carregar e permite atualizar', async () => {
    const api = createFakeApi({ failNext: { method: 'GET', path: '/v1/approvals', status: 500 } });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webErrorServer'));
    expect(screen.getByRole('button', { name: t('commonRefresh') })).toBeInTheDocument();
  });
});

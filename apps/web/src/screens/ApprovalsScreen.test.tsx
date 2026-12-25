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
  seq: 1,
  digest: 'a4bdca3bdfe78b1d240bd9c320725a6dff99e8a2c527377c1cbc15e947c46048',
  decided_at: '',
  expires_at: '2026-11-30T11:00:00Z',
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
    // O digest identifica o recorte aprovado e a tela mostra a expiração.
    expect(screen.getByText(new RegExp(t('webApprovalDigest')))).toBeInTheDocument();
    expect(screen.getByTitle(approval.digest)).toBeInTheDocument();
    expect(screen.getByText(new RegExp(t('webApprovalExpires')))).toBeInTheDocument();
    // A tela avisa que os valores sensíveis são mascarados pelo servidor.
    expect(screen.getByText(t('webApprovalArgsNote'))).toBeInTheDocument();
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
    // A decisão não afirma execução concluída: o recibo chega depois.
    expect(receipt).not.toHaveTextContent(t('webApprovalOutcomeCompleted'));
  });

  it('mostra o recibo guardado depois da execução', async () => {
    const decided = {
      ...approval,
      status: 'approved' as const,
      outcome: 'completed' as const,
      decided_at: '2026-11-29T10:00:00Z',
    };
    const api = createFakeApi({ approvals: [decided] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByText(new RegExp(t('webApprovalOutcomeCompleted')))).toBeInTheDocument();
  });

  it('mostra decisões recentes de qualquer estado antes de limitar o histórico a vinte recibos', async () => {
    const older = Array.from({ length: 20 }, (_, index) => ({
      ...approval,
      id: `older-${index}`,
      action: `anterior-${index}`,
      status: 'approved' as const,
      decided_at: `2026-11-29T10:${String(index).padStart(2, '0')}:00Z`,
    }));
    const denied = {
      ...approval,
      id: 'denied',
      action: 'negativa recente',
      status: 'denied' as const,
      outcome: 'not_run' as const,
      decided_at: '2026-11-30T11:00:00Z',
    };
    const expired = {
      ...denied,
      id: 'expired',
      action: 'expiração recente',
      status: 'expired' as const,
      decided_at: '2026-11-30T12:00:00Z',
    };
    const api = createFakeApi({ approvals: [...older, denied, expired] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    const items = await screen.findAllByRole('listitem');
    expect(items).toHaveLength(20);
    expect(items[0]).toHaveTextContent('expiração recente');
    expect(items[1]).toHaveTextContent('negativa recente');
    expect(items[2]).toHaveTextContent('anterior-19');
    expect(screen.queryByText('anterior-0')).not.toBeInTheDocument();
  });

  it('distingue decisão sem recibo de execução concluída', async () => {
    const withoutReceipt = {
      ...approval,
      status: 'approved' as const,
      outcome: undefined,
      decided_at: '2026-11-29T10:00:00Z',
    };
    const api = createFakeApi({ approvals: [withoutReceipt] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByText(t('webApprovalAwaitingReceipt'))).toBeInTheDocument();
  });

  it('mostra o estado vazio sem decisões', async () => {
    const api = createFakeApi({ approvals: [] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByText(t('approvalEmpty'))).toBeInTheDocument();
    expect(screen.getByText(t('webApprovalsDecidedEmpty'))).toBeInTheDocument();
  });

  it('explica falha ao carregar e permite atualizar', async () => {
    const api = createFakeApi({ failRoutes: [{ method: 'GET', path: '/v1/approvals', status: 500 }] });
    await primeSession(api);
    renderWithProviders(<ApprovalsScreen />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webErrorServer'));
    expect(screen.getByRole('button', { name: t('commonRefresh') })).toBeInTheDocument();
  });
});

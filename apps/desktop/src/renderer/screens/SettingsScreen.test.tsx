import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { aMaestroStatus, aVaultItem, fakeBridge, fakeClient, pending, tr } from '../test/fakes';
import { SettingsScreen } from './SettingsScreen';

const t = tr('en');

function setup(overrides: Parameters<typeof fakeClient>[0] = {}) {
  const client = fakeClient({
    listConnectorSummaries: async () => [],
    listVaultItems: async () => [aVaultItem({ name: 'api-token' }), aVaultItem()],
    getMaestroStatus: async () => aMaestroStatus(),
    ...overrides,
  });
  render(<SettingsScreen client={client} t={t} />);
  return client;
}

function vaultCard() {
  return screen.getByRole('heading', { name: t('settingsVault') }).closest('section') as HTMLElement;
}

describe('SettingsScreen', () => {
  it('mostra carregando enquanto o cofre, o Maestro e os conectores respondem', () => {
    setup({
      listVaultItems: () => pending(),
      getMaestroStatus: () => pending(),
      listConnectorSummaries: () => pending(),
    });
    expect(screen.getAllByText(t('commonLoading'))).toHaveLength(3);
  });

  it('consulta o catálogo MCP só no clique e mostra apenas a contagem segura', async () => {
    const user = userEvent.setup();
    const client = setup({
      listConnectorSummaries: async () => [
        {
          id: 'local',
          name: 'Conector de teste',
          transport: 'stdio',
        },
      ],
      probeConnectorCatalog: async () => ({ tool_count: 1 }),
    });
    expect(await screen.findByText('Conector de teste')).toBeInTheDocument();
    expect(screen.getByText(t('settingsConnectorStdio'))).toBeInTheDocument();
    expect(client.probeConnectorCatalog).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: t('settingsConnectorTest') }));
    expect(client.probeConnectorCatalog).toHaveBeenCalledExactlyOnceWith('local');
    expect(await screen.findByText(t('settingsConnectorToolCount').replace('{count}', '1'))).toBeInTheDocument();
    expect(
      screen.queryByText(/private-command|private-arg|private-url|private-tool|raw payload/),
    ).not.toBeInTheDocument();
  });

  it.each(['http', 'stdio'] as const)('oculta erros brutos e orienta pelo transporte %s', async (transport) => {
    const user = userEvent.setup();
    const client = setup({
      listConnectorSummaries: vi
        .fn()
        .mockRejectedValueOnce(new Error('private-list-error'))
        .mockResolvedValueOnce([{ id: 'remote', name: 'Endpoint de teste', transport }]),
      probeConnectorCatalog: async () => Promise.reject(new Error('private-catalog-error')),
    });
    expect(await screen.findByText(t('settingsConnectorListError'))).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('commonRetry') }));
    expect(await screen.findByText('Endpoint de teste')).toBeInTheDocument();
    expect(client.probeConnectorCatalog).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: t('settingsConnectorTest') }));
    const error = await screen.findByRole('alert');
    expect(error).toHaveTextContent(t('settingsConnectorTestError'));
    expect(error).toHaveTextContent(
      t(transport === 'stdio' ? 'settingsConnectorHintStdio' : 'settingsConnectorHintHttp'),
    );
    expect(error).not.toHaveTextContent(
      t(transport === 'stdio' ? 'settingsConnectorHintHttp' : 'settingsConnectorHintStdio'),
    );
    expect(screen.queryByText(/private-list-error|private-catalog-error/)).not.toBeInTheDocument();
  });

  it('mostra a lista MCP vazia sem testar conectores', async () => {
    const client = setup();
    expect(await screen.findByText(t('settingsConnectorEmpty'))).toBeInTheDocument();
    expect(client.probeConnectorCatalog).not.toHaveBeenCalled();
  });

  it('lista nomes do cofre e protege o token da API', async () => {
    setup();
    expect(await screen.findByText('anthropic-api-key')).toBeInTheDocument();
    const tokenRow = screen.getByText('api-token').closest('li') as HTMLElement;
    expect(within(tokenRow).getByText(t('settingsSecretProtected'))).toBeInTheDocument();
    expect(within(tokenRow).queryByRole('button')).not.toBeInTheDocument();
  });

  it('mostra vazio quando o cofre não tem itens', async () => {
    setup({ listVaultItems: async () => [] });
    expect(await screen.findByText(t('settingsVaultEmpty'))).toBeInTheDocument();
  });

  it('anuncia a falha ao carregar o cofre', async () => {
    setup({ listVaultItems: async () => Promise.reject(new Error('locked')) });
    expect(await within(vaultCard()).findByRole('alert')).toHaveTextContent(t('settingsVaultLoadError'));
  });

  it('salva um segredo sem mostrar o valor e limpa o formulário', async () => {
    const user = userEvent.setup();
    const client = setup({ setVaultSecret: async () => {} });
    await screen.findByText('anthropic-api-key');
    const save = screen.getByRole('button', { name: t('commonSave') });
    expect(save).toBeDisabled();
    await user.type(screen.getByLabelText(t('settingsSecretName')), ' github-token ');
    const value = screen.getByLabelText(t('settingsSecretValue'));
    expect(value).toHaveAttribute('type', 'password');
    await user.type(value, 'ghp_fake');
    await user.keyboard('{Enter}');

    expect(client.setVaultSecret).toHaveBeenCalledWith('github-token', 'ghp_fake');
    expect(await screen.findByText(t('settingsSecretSaved'))).toBeInTheDocument();
    expect(value).toHaveValue('');
    expect(screen.queryByText('ghp_fake')).not.toBeInTheDocument();
  });

  it('anuncia o erro ao salvar', async () => {
    const user = userEvent.setup();
    setup({ setVaultSecret: async () => Promise.reject(new Error('invalid name')) });
    await screen.findByText('anthropic-api-key');
    await user.type(screen.getByLabelText(t('settingsSecretName')), 'x');
    await user.type(screen.getByLabelText(t('settingsSecretValue')), 'y');
    await user.click(screen.getByRole('button', { name: t('commonSave') }));
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid name');
  });

  it('só apaga depois de confirmar', async () => {
    const user = userEvent.setup();
    const client = setup({ deleteVaultSecret: async () => {} });
    const row = (await screen.findByText('anthropic-api-key')).closest('li') as HTMLElement;
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);

    await user.click(within(row).getByRole('button', { name: t('commonDelete') }));
    expect(confirm).toHaveBeenCalledWith(t('settingsSecretDeleteConfirm'));
    expect(client.deleteVaultSecret).not.toHaveBeenCalled();

    await user.click(within(row).getByRole('button', { name: t('commonDelete') }));
    expect(client.deleteVaultSecret).toHaveBeenCalledWith('anthropic-api-key');
  });

  it('liga a abertura com o sistema pela ponte', async () => {
    const user = userEvent.setup();
    setup();
    const box = screen.getByRole('checkbox', { name: t('settingsStartupEnable') });
    await waitFor(() => expect(box).toBeEnabled());
    expect(box).not.toBeChecked();
    await user.click(box);
    expect(fakeBridge.api.setLaunchAtLogin).toHaveBeenCalledWith(true);
    await waitFor(() => expect(box).toBeChecked());
  });

  it('mostra a versão do Maestro e oferece a atualização disponível', async () => {
    const user = userEvent.setup();
    const client = setup({
      getMaestroStatus: async () =>
        aMaestroStatus({ update_available: { version: '1.3.0' }, rollback_available: true }),
      installMaestro: async () => aMaestroStatus({ version: '1.3.0' }),
    });
    expect(await screen.findByText('1.2.0')).toBeInTheDocument();
    expect(screen.getByText('1.3.0')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('maestroRollback') })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('maestroUpdate') }));
    expect(client.installMaestro).toHaveBeenCalledWith('1.3.0');
  });

  it('anuncia a falha de uma ação do Maestro', async () => {
    const user = userEvent.setup();
    setup({ updateMaestro: async () => Promise.reject(new Error('npm missing')) });
    await user.click(await screen.findByRole('button', { name: t('maestroUpdate') }));
    expect(await screen.findByRole('alert')).toHaveTextContent(t('maestroActionError'));
  });
});

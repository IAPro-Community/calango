import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { LoginScreen } from './LoginScreen';
import { createFakeApi, sessionFixture } from '../test/fakeApi';
import { t } from '../test/i18n';
import { renderWithProviders } from '../test/render';

describe('LoginScreen', () => {
  it('tem rótulos acessíveis e explica como obter o código', () => {
    vi.stubGlobal('fetch', createFakeApi().fetch);
    renderWithProviders(<LoginScreen onLoggedIn={() => {}} />);

    expect(screen.getByRole('heading', { name: t('webLoginHeading') })).toBeInTheDocument();
    expect(screen.getByLabelText(new RegExp(t('webLoginCodeLabel')))).toBeInTheDocument();
    expect(screen.getByLabelText(new RegExp(t('webLoginDeviceName')))).toBeInTheDocument();
    // O envio começa desabilitado e habilita ao digitar o código.
    expect(screen.getByRole('button', { name: t('webLoginSubmit') })).toBeDisabled();
    fireEvent.change(screen.getByLabelText(new RegExp(t('webLoginCodeLabel'))), { target: { value: 'ABCD2345' } });
    expect(screen.getByRole('button', { name: t('webLoginSubmit') })).toBeEnabled();
    expect(screen.getByText(t('webLoginStepDesktop'))).toBeInTheDocument();
  });

  it('mostra erro recuperável para código inválido, sem sair da tela', async () => {
    const api = createFakeApi({ pairingCode: 'ABCD2345' });
    vi.stubGlobal('fetch', api.fetch);
    const onLoggedIn = vi.fn();
    renderWithProviders(<LoginScreen onLoggedIn={onLoggedIn} />);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(new RegExp(t('webLoginCodeLabel'))), 'ZZZZ9999');
    await user.click(screen.getByRole('button', { name: t('webLoginSubmit') }));

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webLoginInvalid'));
    expect(onLoggedIn).not.toHaveBeenCalled();
  });

  it('entrega a sessão quando o código confere', async () => {
    const api = createFakeApi({ pairingCode: 'ABCD2345' });
    vi.stubGlobal('fetch', api.fetch);
    const onLoggedIn = vi.fn();
    renderWithProviders(<LoginScreen onLoggedIn={onLoggedIn} />);

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(new RegExp(t('webLoginCodeLabel'))), 'abcd2345');
    await user.type(screen.getByLabelText(new RegExp(t('webLoginDeviceName'))), 'Meu navegador');
    await user.click(screen.getByRole('button', { name: t('webLoginSubmit') }));

    await waitFor(() => expect(onLoggedIn).toHaveBeenCalledOnce());
    const session = sessionFixture();
    expect(onLoggedIn).toHaveBeenCalledWith(expect.objectContaining({ device_name: session.device_name }));
  });
});

import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { ConversationsScreen } from './ConversationsScreen';
import { conversationFixture, createFakeApi, messageFixture, runFixture } from '../test/fakeApi';
import { t } from '../test/i18n';
import { renderWithProviders } from '../test/render';
import { primeSession } from '../test/session';

describe('ConversationsScreen', () => {
  it('seleciona a primeira conversa após o carregamento', async () => {
    const api = createFakeApi({
      conversations: [conversationFixture({ id: 'conv-1', title: 'Plano de hoje' })],
    });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    expect(
      await screen.findByRole('heading', { name: 'Conversas · Plano de hoje' }, { timeout: 8000 }),
    ).toBeInTheDocument();
    const selected = screen.getByRole('button', { name: 'Plano de hoje' });
    expect(selected).toHaveAttribute('aria-current', 'true');
    expect(screen.getByRole('textbox', { name: t('conversationMessageLabel') })).toBeInTheDocument();
  });

  it('marca a conversa selecionada como lida e mostra mensagens novas como não lidas', async () => {
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Plano de hoje' }),
        conversationFixture({ id: 'conv-2', title: 'Revisão do produto', unread: 2 }),
      ],
    });
    await primeSession(api);
    const { stream } = renderWithProviders(<ConversationsScreen />);

    const conversation = within(await screen.findByRole('list'))
      .getAllByRole('button', { name: /Revisão do produto/ })
      .find((button) => button.getAttribute('aria-label') === null);
    if (conversation === undefined) throw new Error('Botão da conversa não encontrado.');
    await userEvent.click(conversation);
    await waitFor(() => {
      expect(
        api.calls.some(
          (call) =>
            call.method === 'PATCH' &&
            call.path === '/v1/conversations/conv-2' &&
            (call.body as { read?: boolean }).read === true,
        ),
      ).toBe(true);
    });
    expect(within(conversation).queryByText('2')).not.toBeInTheDocument();
    expect(api.state.conversations.find((item) => item.id === 'conv-2')?.last_read_at).toBeDefined();
    expect(api.state.conversations.find((item) => item.id === 'conv-2')?.pinned ?? false).toBe(false);
    expect(api.state.conversations.find((item) => item.id === 'conv-2')?.archived ?? false).toBe(false);

    const newMessage = messageFixture({
      id: 'msg-new',
      conversation_id: 'conv-2',
      author_kind: 'agent',
      author_id: 'agent-1',
      body: 'Atualização nova',
      created_at: new Date(Date.now() + 1_000).toISOString(),
    });
    api.state.messages['conv-2'] = [...(api.state.messages['conv-2'] ?? []), newMessage];
    api.state.conversations = api.state.conversations.map((item) =>
      item.id === 'conv-2' ? { ...item, unread: 1 } : item,
    );
    stream.emit({ type: 'message.created', data: newMessage });
    await userEvent.click(screen.getByRole('button', { name: t('commonRefresh') }));

    expect(await within(conversation).findByText('1')).toBeInTheDocument();
  });

  it('abre a criação sob demanda, cria e seleciona a conversa nova', async () => {
    const api = createFakeApi({
      conversations: [conversationFixture({ id: 'conv-1', title: 'Existente' })],
    });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    const create = screen.getByRole('button', { name: t('actionNewConversation') });
    expect(create).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByLabelText(t('conversationTitleLabel'))).not.toBeInTheDocument();

    await userEvent.click(create);
    expect(screen.getByRole('button', { name: t('commonClose') })).toHaveAttribute('aria-expanded', 'true');
    await userEvent.type(screen.getByLabelText(t('conversationTitleLabel')), 'Revisão do produto');
    await userEvent.click(screen.getByRole('button', { name: t('actionNewConversation') }));

    expect(
      await screen.findByRole('heading', { name: 'Conversas · Revisão do produto' }, { timeout: 8000 }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revisão do produto' })).toHaveAttribute('aria-current', 'true');
    expect(screen.queryByLabelText(t('conversationTitleLabel'))).not.toBeInTheDocument();
    const createCall = api.calls.find((call) => call.method === 'POST' && call.path === '/v1/conversations');
    expect(createCall?.body).toEqual({ agent_id: 'agent-1', title: 'Revisão do produto' });
  });

  it('lista conversas, mostra a conversa vazia e envia mensagem com uma única cópia', async () => {
    const api = createFakeApi({
      conversations: [conversationFixture({ id: 'conv-1', title: 'Plano de hoje' })],
      messages: { 'conv-1': [messageFixture({ id: 'msg-1', body: 'Bom dia', author_kind: 'person' })] },
    });
    await primeSession(api);
    const { stream } = renderWithProviders(<ConversationsScreen />);

    const list = await screen.findByRole('list');
    await userEvent.click(within(list).getByRole('button', { name: 'Plano de hoje' }));

    expect(await screen.findByText('Bom dia')).toBeInTheDocument();
    expect(screen.getByRole('log', { name: t('conversationMessagesLabel') })).toBeInTheDocument();

    const user = userEvent.setup();
    await user.type(screen.getByLabelText(t('conversationMessageLabel')), 'Qual é o plano?');
    await user.click(screen.getByRole('button', { name: t('actionSend') }));

    expect(await screen.findByText('Qual é o plano?')).toBeInTheDocument();
    const sent = Object.values(api.state.messages['conv-1']).at(-1);
    expect(sent?.body).toBe('Qual é o plano?');

    // O mesmo frame entregue de novo não duplica a mensagem.
    stream.emit({ type: 'message.created', data: sent });
    await waitFor(() => expect(screen.getAllByText('Qual é o plano?')).toHaveLength(1));

    // E o recarregamento por REST também não duplica o histórico.
    stream.resync();
    await waitFor(() => expect(screen.getAllByText('Qual é o plano?')).toHaveLength(1));
    expect(screen.getAllByText('Bom dia')).toHaveLength(1);
  });

  it('mostra o estado da execução, permite cancelar e não repete o cancelamento', async () => {
    const api = createFakeApi();
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await userEvent.click(await screen.findByRole('button', { name: 'Conversa' }));
    const user = userEvent.setup();
    await user.type(screen.getByLabelText(t('conversationMessageLabel')), 'Rodar');
    await user.click(screen.getByRole('button', { name: t('actionSend') }));

    expect(await screen.findByText(t('runRunning'))).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('actionStop') }));
    await waitFor(() => expect(screen.getByText(t('runStopped'))).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: t('actionStop') })).not.toBeInTheDocument();
    expect(api.calls.filter((call) => call.path.endsWith('/stop'))).toHaveLength(1);
  });

  it('atualiza o estado pelo stream sem polling extra', async () => {
    const api = createFakeApi({
      messages: { 'conv-1': [messageFixture({ id: 'msg-1', body: 'Oi' })] },
      runs: { 'run-1': runFixture({ id: 'run-1', status: 'running', conversation_id: 'conv-1' }) },
    });
    await primeSession(api);
    const { stream } = renderWithProviders(<ConversationsScreen />);

    await userEvent.click(await screen.findByRole('button', { name: 'Conversa' }));
    const user = userEvent.setup();
    await user.type(screen.getByLabelText(t('conversationMessageLabel')), 'Mensagem');
    await user.click(screen.getByRole('button', { name: t('actionSend') }));

    const runningRun = Object.values(api.state.runs).at(-1);
    expect(runningRun).toBeDefined();
    stream.emit({ type: 'run.finished', data: { ...runningRun, status: 'done' } });
    expect(await screen.findByText(t('runDone'))).toBeInTheDocument();
  });

  it('traduz o código de erro da execução, sem despejar texto interno', async () => {
    const api = createFakeApi({ sendRun: { status: 'failed', error_code: 'budget_exceeded' } });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await userEvent.click(await screen.findByRole('button', { name: 'Conversa' }));
    const user = userEvent.setup();
    await user.type(screen.getByLabelText(t('conversationMessageLabel')), 'Quebra o orçamento');
    await user.click(screen.getByRole('button', { name: t('actionSend') }));

    expect(await screen.findByText(t('webRunErrorBudgetExceeded'))).toBeInTheDocument();
    expect(screen.queryByText(/budget_exceeded/)).not.toBeInTheDocument();
  });

  it('mostra erro recuperável quando a lista falha', async () => {
    const api = createFakeApi({ failRoutes: [{ method: 'GET', path: '/v1/conversations', status: 500 }] });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    expect(await screen.findByRole('alert')).toHaveTextContent(t('webErrorServer'));
    expect(screen.getByRole('button', { name: t('commonRefresh') })).toBeInTheDocument();
  });

  it('fixa, arquiva, restaura e busca conversas sem alterar a seleção', async () => {
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Plano de hoje' }),
        conversationFixture({ id: 'conv-2', title: 'Revisão do produto' }),
      ],
    });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await screen.findByRole('heading', { name: 'Conversas · Plano de hoje' }, { timeout: 8000 });
    await userEvent.click(screen.getByRole('button', { name: `${t('conversationPin')}: Revisão do produto` }));
    const items = screen.getAllByRole('listitem').map((item) => item.textContent ?? '');
    expect(items[0]).toContain('Revisão do produto');

    await userEvent.click(screen.getByRole('button', { name: `${t('conversationArchive')}: Plano de hoje` }));
    expect(screen.queryByRole('button', { name: 'Plano de hoje' })).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Conversas · Plano de hoje' })).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: t('conversationShowArchived') }));
    const rowButtons = screen
      .getAllByRole('button', { name: /Plano de hoje/ })
      .filter((button) => button.getAttribute('aria-label') === null);
    expect(rowButtons).toHaveLength(1);

    await userEvent.type(screen.getByRole('searchbox'), 'zzz');
    expect(await screen.findByText(t('conversationNoResults'))).toBeInTheDocument();
    // A organização é durável no daemon (PATCH /v1/conversations/{id}), não em localStorage.
    expect(api.calls.filter((call) => call.method === 'PATCH').map((call) => call.path)).toEqual([
      '/v1/conversations/conv-2',
      '/v1/conversations/conv-1',
    ]);
    expect(api.state.conversations.find((c) => c.id === 'conv-2')?.pinned).toBe(true);
    expect(api.state.conversations.find((c) => c.id === 'conv-1')?.archived).toBe(true);
    expect(window.localStorage.getItem('calango.web.conversationOrganization.v1')).toBeNull();
  }, 15000);

  it('busca pelo nome do agente no daemon, com pausa na digitação, e mantém a caixa de busca sem resultado (#431)', async () => {
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Plano de hoje', agent_name: 'Estrela' }),
        conversationFixture({ id: 'conv-2', title: 'Compras', agent_name: 'Lua' }),
      ],
    });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await screen.findByRole('button', { name: 'Compras' }, { timeout: 8000 });
    await userEvent.type(screen.getByRole('searchbox'), 'lua');
    // O título "Compras" não contém "lua": só o nome do agente casa.
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Plano de hoje' })).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: 'Compras' })).toBeInTheDocument();
    // Uma busca por rascunho não dispara um pedido por tecla: uma só chamada com o texto final.
    const searches = api.calls.filter((call) => call.path.startsWith('/v1/conversations?') && call.path.includes('q='));
    expect(searches.map((call) => new URL(call.path, 'http://x').searchParams.get('q'))).toEqual(['lua']);

    // Sem resultado, a caixa continua na tela para limpar a busca.
    await userEvent.clear(screen.getByRole('searchbox'));
    await userEvent.type(screen.getByRole('searchbox'), 'zzz');
    expect(await screen.findByText(t('conversationNoResults'))).toBeInTheDocument();
    expect(screen.getByRole('searchbox')).toBeInTheDocument();
    await userEvent.clear(screen.getByRole('searchbox'));
    expect(await screen.findByRole('button', { name: 'Plano de hoje' })).toBeInTheDocument();
  }, 20000);

  it('a busca acha título com acento sem digitar o acento e limita o texto a 200 caracteres (#431)', async () => {
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Reunião de equipe', agent_name: 'Órion' }),
        conversationFixture({ id: 'conv-2', title: 'Compras', agent_name: 'Lua' }),
      ],
    });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await screen.findByRole('button', { name: 'Compras' }, { timeout: 8000 });
    expect(screen.getByRole('searchbox')).toHaveAttribute('maxlength', '200');
    await userEvent.type(screen.getByRole('searchbox'), 'REUNIAO');
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Compras' })).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: 'Reunião de equipe' })).toBeInTheDocument();
  }, 20000);

  it('carrega a lista em páginas e acrescenta a próxima sob demanda (#431)', async () => {
    const conversations = Array.from({ length: 60 }, (_, i) =>
      conversationFixture({ id: `conv-${i + 1}`, title: `Conversa ${String(i + 1).padStart(2, '0')}` }),
    );
    const api = createFakeApi({ conversations });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await screen.findByRole('button', { name: 'Conversa 01' }, { timeout: 8000 });
    expect(screen.queryByRole('button', { name: 'Conversa 51' })).not.toBeInTheDocument();
    const first = api.calls.find((call) => call.path.startsWith('/v1/conversations?'));
    expect(first?.path).toContain('limit=50');

    await userEvent.click(screen.getByRole('button', { name: t('conversationLoadMore') }));
    expect(await screen.findByRole('button', { name: 'Conversa 60' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Conversa 01' })).toBeInTheDocument();
    expect(screen.getAllByRole('listitem')).toHaveLength(60);
    // Na última página não resta botão.
    expect(screen.queryByRole('button', { name: t('conversationLoadMore') })).not.toBeInTheDocument();
  }, 20000);

  it('uma busca nova volta para a primeira página e fixar continua valendo com páginas carregadas (#431)', async () => {
    const conversations = Array.from({ length: 55 }, (_, i) =>
      conversationFixture({
        id: `conv-${i + 1}`,
        title: `Item ${String(i + 1).padStart(2, '0')}`,
        agent_name: i < 52 ? 'Rastro' : 'Brisa',
      }),
    );
    const api = createFakeApi({ conversations });
    await primeSession(api);
    renderWithProviders(<ConversationsScreen />);

    await screen.findByRole('button', { name: 'Item 01' }, { timeout: 8000 });
    await userEvent.click(screen.getByRole('button', { name: t('conversationLoadMore') }));
    await screen.findByRole('button', { name: 'Item 55' });
    await userEvent.click(screen.getByRole('button', { name: `${t('conversationPin')}: Item 55` }));
    expect(screen.getAllByRole('listitem')[0]?.textContent).toContain('Item 55');

    await userEvent.type(screen.getByRole('searchbox'), 'brisa');
    await waitFor(() => expect(screen.getAllByRole('listitem')).toHaveLength(3));
    expect(screen.queryByRole('button', { name: t('conversationLoadMore') })).not.toBeInTheDocument();
  }, 25000);

  it('mantém as duas mudanças quando as respostas de organização chegam fora de ordem', async () => {
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Plano de hoje' }),
        conversationFixture({ id: 'conv-2', title: 'Compras' }),
      ],
    });
    await primeSession(api);
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let delivered = false;
    let patches = 0;
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      const response = await api.fetch(input, init);
      if (init?.method === 'PATCH') {
        patches += 1;
        if (patches === 1) {
          await held;
          delivered = true;
        }
      }
      return response;
    });
    renderWithProviders(<ConversationsScreen />);

    // Fixar fica sem resposta; arquivar a mesma conversa responde antes.
    await userEvent.click(await screen.findByRole('button', { name: `${t('conversationPin')}: Compras` }));
    await userEvent.click(screen.getByRole('button', { name: `${t('conversationArchive')}: Compras` }));
    await waitFor(() => expect(screen.queryByRole('button', { name: /Compras$/ })).not.toBeInTheDocument());
    release();
    await waitFor(() => expect(delivered).toBe(true));
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(screen.queryByRole('button', { name: /Compras$/ })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: t('conversationShowArchived') }));
    expect(screen.getByRole('button', { name: `${t('conversationUnpin')}: Compras` })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: `${t('conversationRestore')}: Compras` })).toBeInTheDocument();
  }, 15000);

  // Atualização: a versão anterior da Web guardava {pinned, archived} neste navegador.
  it('leva a organização antiga do navegador para o daemon uma única vez', async () => {
    const key = 'calango.web.conversationOrganization.v1';
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'conv-1', title: 'Plano de hoje' }),
        conversationFixture({ id: 'conv-2', title: 'Compras' }),
        conversationFixture({ id: 'conv-3', title: 'Viagem' }),
      ],
    });
    await primeSession(api);
    window.localStorage.setItem(key, JSON.stringify({ pinned: ['conv-2', 'de-outra-conta'], archived: ['conv-1'] }));
    const first = renderWithProviders(<ConversationsScreen />);

    const unpin = await screen.findByRole('button', { name: `${t('conversationUnpin')}: Compras` });
    const patches = () => api.calls.filter((call) => call.method === 'PATCH').map((call) => [call.path, call.body]);
    expect(patches()).toEqual([
      ['/v1/conversations/conv-1', { archived: true }],
      ['/v1/conversations/conv-2', { pinned: true }],
    ]);
    // O que não é desta sessão não é enviado nem apagado.
    expect(JSON.parse(window.localStorage.getItem(key) ?? '')).toEqual({ pinned: ['de-outra-conta'], archived: [] });

    // Desfazer depois da migração continua valendo na próxima abertura.
    await userEvent.click(unpin);
    await screen.findByRole('button', { name: `${t('conversationPin')}: Compras` });
    first.unmount();
    renderWithProviders(<ConversationsScreen />);
    await screen.findByRole('button', { name: `${t('conversationPin')}: Compras` });
    expect(patches()).toHaveLength(3);
  }, 15000);

  it.each([
    ['archived', 'pinned', 'conversationRestore'],
    ['pinned', 'archived', 'conversationUnpin'],
  ] as const)('preserva o outro campo ao desfazer %s durante a migração', async (manual, other, action) => {
    const key = 'calango.web.conversationOrganization.v1';
    const api = createFakeApi({
      conversations: [
        conversationFixture({ id: 'a', title: 'Primeira' }),
        conversationFixture({ id: 'b', title: 'Segunda', [manual]: true }),
      ],
    });
    await primeSession(api);
    window.localStorage.setItem(key, JSON.stringify({ pinned: ['a', 'b', 'fora'], archived: ['b', 'fora'] }));
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      const response = await api.fetch(input, init);
      if (init?.method === 'PATCH' && String(input).endsWith('/a')) await held;
      return response;
    });
    renderWithProviders(<ConversationsScreen />);
    await waitFor(() => expect(api.state.conversations[0]?.pinned).toBe(true));
    if (manual === 'archived')
      await userEvent.click(screen.getByRole('button', { name: t('conversationShowArchived') }));
    await userEvent.click(await screen.findByRole('button', { name: t(action) + ': Segunda' }));
    try {
      await waitFor(() => expect(JSON.parse(window.localStorage.getItem(key) ?? '{}')[manual]).not.toContain('b'));
      expect(JSON.parse(window.localStorage.getItem(key) ?? '{}')[other]).toContain('b');
    } finally {
      release();
    }
    await waitFor(() => expect(api.state.conversations[1]).toMatchObject({ [manual]: false, [other]: true }));
    expect(api.calls.filter((c) => c.method === 'PATCH' && c.path.endsWith('/b')).map((c) => c.body)).toEqual([
      { [manual]: false },
      { [other]: true },
    ]);
    expect(JSON.parse(window.localStorage.getItem(key) ?? '{}')).toEqual({ pinned: ['fora'], archived: ['fora'] });
  });

  it('ordena a decisão manual depois de um PATCH legado do mesmo campo já em voo', async () => {
    const api = createFakeApi({ conversations: [conversationFixture({ id: 'a', title: 'Primeira' })] });
    await primeSession(api);
    window.localStorage.setItem(
      'calango.web.conversationOrganization.v1',
      JSON.stringify({ pinned: ['a'], archived: [] }),
    );
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let patches = 0;
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method === 'PATCH' && ++patches === 1) await held;
      return api.fetch(input, init);
    });
    renderWithProviders(<ConversationsScreen />);
    await waitFor(() => expect(patches).toBe(1));
    // Outra atualização do daemon reflete a fixação enquanto o PATCH antigo está em trânsito.
    api.state.conversations[0]!.pinned = true;
    await userEvent.click(screen.getByRole('button', { name: t('commonRefresh') }));
    await userEvent.click(await screen.findByRole('button', { name: t('conversationUnpin') + ': Primeira' }));
    try {
      expect(patches).toBe(1);
    } finally {
      release();
    }
    await waitFor(() => expect(api.state.conversations[0]?.pinned).toBe(false));
    expect(api.calls.filter((c) => c.method === 'PATCH').map((c) => c.body)).toEqual([
      { pinned: true },
      { pinned: false },
    ]);
  });

  it('mantém no navegador o que o daemon não conseguiu gravar', async () => {
    const key = 'calango.web.conversationOrganization.v1';
    const api = createFakeApi({ conversations: [conversationFixture({ id: 'conv-1', title: 'Plano de hoje' })] });
    await primeSession(api);
    const stored = JSON.stringify({ pinned: ['conv-1'], archived: [] });
    window.localStorage.setItem(key, stored);
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) =>
      init?.method === 'PATCH' ? new Response('{}', { status: 500 }) : api.fetch(input, init),
    );
    renderWithProviders(<ConversationsScreen />);

    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(window.localStorage.getItem(key)).toBe(stored);
  });
});

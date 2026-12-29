import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { anAccount, anAgent, fakeClient, tr } from '../test/fakes';
import { AgentsScreen } from './AgentsScreen';

const t = tr('en');

function accountForm() {
  return screen.getByLabelText(t('accountKind')).closest('form') as HTMLFormElement;
}

describe('AgentsScreen', () => {
  it('pede uma conta antes de criar agente e mostra vazio', async () => {
    render(
      <AgentsScreen client={fakeClient({ listAgents: async () => [], listProviderAccounts: async () => [] })} t={t} />,
    );
    expect(await screen.findByText(t('agentNeedsAccount'))).toBeInTheDocument();
    expect(screen.getByText(t('agentEmpty'))).toBeInTheDocument();
    // Sem contas, nenhuma lista vazia é anunciada ao leitor de tela.
    expect(screen.queryByRole('list')).not.toBeInTheDocument();
  });

  it('cria conta Codex sem pedir segredo', async () => {
    const user = userEvent.setup();
    let accounts: ReturnType<typeof anAccount>[] = [];
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => accounts,
      createProviderAccount: async () => {
        accounts = [anAccount()];
        return accounts[0];
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByText(t('agentNeedsAccount'));
    expect(within(accountForm()).queryByLabelText(t('accountApiKey'))).not.toBeInTheDocument();
    await user.click(within(accountForm()).getByRole('button', { name: t('accountCreate') }));
    expect(client.createProviderAccount).toHaveBeenCalledWith({ kind: 'codex', label: 'default' });
    expect(client.setVaultSecret).not.toHaveBeenCalled();
    expect(await screen.findByLabelText(t('agentName'))).toBeInTheDocument();
  });

  it('guarda a chave Anthropic no cofre e limpa o campo', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [],
      createProviderAccount: async () =>
        anAccount({ kind: 'anthropic', key: 'anthropic/work', label: 'work', secret_item: 'anthropic-work-api-key' }),
      setVaultSecret: async () => {},
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByText(t('agentNeedsAccount'));
    const form = within(accountForm());
    await user.selectOptions(form.getByLabelText(t('accountKind')), 'anthropic');
    await user.clear(form.getByLabelText(t('accountLabel')));
    await user.type(form.getByLabelText(t('accountLabel')), 'work');
    const key = form.getByLabelText(t('accountApiKey'));
    expect(key).toHaveAttribute('type', 'password');
    expect(key).toHaveAttribute('autocomplete', 'off');
    await user.type(key, 'sk-ant-teste');
    await user.click(form.getByRole('button', { name: t('accountCreate') }));

    expect(client.createProviderAccount).toHaveBeenCalledWith({ kind: 'anthropic', label: 'work' });
    expect(client.setVaultSecret).toHaveBeenCalledWith('anthropic-work-api-key', 'sk-ant-teste');
    expect(key).toHaveValue('');
  });

  it('retoma a gravação no cofre sem recriar a conta nem exibir o erro bruto', async () => {
    const user = userEvent.setup();
    const account = anAccount({ kind: 'anthropic', key: 'anthropic/default', secret_item: 'anthropic-api-key' });
    let stored = false;
    let writes = 0;
    let failRefresh = true;
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => {
        if (stored && failRefresh) {
          failRefresh = false;
          throw new Error('offline');
        }
        return stored ? [account] : [];
      },
      createProviderAccount: async () => {
        if (stored) throw new Error('account already exists');
        stored = true;
        return account;
      },
      setVaultSecret: async (_item, value) => {
        if (++writes === 1) throw new Error(value);
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByText(t('agentNeedsAccount'));
    const form = within(accountForm());
    await user.selectOptions(form.getByLabelText(t('accountKind')), 'anthropic');
    const key = form.getByLabelText(t('accountApiKey'));
    await user.type(key, 'fixture-only');
    await user.click(form.getByRole('button', { name: t('accountCreate') }));
    expect(await form.findByRole('alert')).toHaveTextContent(t('webErrorGeneric'));
    expect(form.getByRole('alert')).not.toHaveTextContent('fixture-only');
    await user.click(form.getByRole('button', { name: t('commonRetry') }));
    expect(client.createProviderAccount).toHaveBeenCalledTimes(1);
    expect(await form.findByRole('alert')).toHaveTextContent('offline');
    expect(client.setVaultSecret).toHaveBeenCalledTimes(1);
    await user.click(form.getByRole('button', { name: t('commonRetry') }));
    expect(client.createProviderAccount).toHaveBeenCalledTimes(1);
    expect(client.setVaultSecret).toHaveBeenCalledTimes(2);
    expect(client.setVaultSecret).toHaveBeenLastCalledWith('anthropic-api-key', 'fixture-only');
    expect(key).toHaveValue('');
    expect(form.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('não reaproveita o destino do cofre se a conta foi substituída entre as tentativas', async () => {
    const user = userEvent.setup();
    const account = anAccount({ kind: 'anthropic', key: 'anthropic/default', secret_item: 'anthropic-api-key' });
    let replaced = false;
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => (replaced ? [{ ...account, id: 'another-account' }] : []),
      createProviderAccount: async () => account,
      setVaultSecret: async () => {
        throw new Error('temporary failure');
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByRole('option', { name: 'Anthropic' });
    const form = within(accountForm());
    await user.selectOptions(form.getByLabelText(t('accountKind')), 'anthropic');
    const key = form.getByLabelText(t('accountApiKey'));
    await user.type(key, 'fixture-only');
    await user.click(form.getByRole('button', { name: t('accountCreate') }));
    replaced = true;
    await user.click(await form.findByRole('button', { name: t('commonRetry') }));
    expect(await form.findByRole('alert')).toHaveTextContent(t('accountVaultDestinationMissing'));
    expect(client.createProviderAccount).toHaveBeenCalledTimes(1);
    expect(client.setVaultSecret).toHaveBeenCalledTimes(1);
    expect(key).toHaveValue('');
  });

  it('descarta o destino e a chave ao mudar o rótulo após falha no cofre', async () => {
    const user = userEvent.setup();
    const account = anAccount({ kind: 'anthropic', key: 'anthropic/default', secret_item: 'anthropic-api-key' });
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [],
      createProviderAccount: async (input) => {
        if (input.label !== 'default') throw new Error('account already exists');
        return account;
      },
      setVaultSecret: async () => {
        throw new Error('temporary failure');
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByText(t('agentNeedsAccount'));
    const form = within(accountForm());
    await user.selectOptions(form.getByLabelText(t('accountKind')), 'anthropic');
    const key = form.getByLabelText(t('accountApiKey'));
    await user.type(key, 'first-fixture');
    await user.click(form.getByRole('button', { name: t('accountCreate') }));
    await form.findByRole('button', { name: t('commonRetry') });
    await user.clear(form.getByLabelText(t('accountLabel')));
    await user.type(form.getByLabelText(t('accountLabel')), 'work');
    expect(key).toHaveValue('');
    await user.type(key, 'second-fixture');
    await user.click(form.getByRole('button', { name: t('accountCreate') }));
    expect(await form.findByRole('alert')).toHaveTextContent('account already exists');
    expect(client.createProviderAccount).toHaveBeenLastCalledWith({ kind: 'anthropic', label: 'work' });
    expect(client.setVaultSecret).toHaveBeenCalledTimes(1);
  });

  it('lista somente os providers habilitados pelo daemon', async () => {
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [],
      listProviderKinds: async () => [{ kind: 'anthropic', display_name: 'Anthropic', auth_kind: 'api_key' }],
    });
    render(<AgentsScreen client={client} t={t} />);
    expect(await screen.findByRole('option', { name: 'Anthropic' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'Codex' })).not.toBeInTheDocument();
    expect(await screen.findByLabelText(t('accountApiKey'))).toBeInTheDocument();
  });

  it('mostra o erro da conta no formulário', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [],
      createProviderAccount: async () => Promise.reject(new Error('account already exists')),
    });
    render(<AgentsScreen client={client} t={t} />);
    await screen.findByText(t('agentNeedsAccount'));
    await user.click(within(accountForm()).getByRole('button', { name: t('accountCreate') }));
    expect(await within(accountForm()).findByText('account already exists')).toBeInTheDocument();
  });

  it('cria agente com a conta escolhida e lista o resultado', async () => {
    const user = userEvent.setup();
    let agents: ReturnType<typeof anAgent>[] = [];
    const client = fakeClient({
      listAgents: async () => agents,
      listProviderAccounts: async () => [anAccount()],
      createAgent: async (input) => {
        agents = [anAgent({ name: input.name, role: input.role })];
        return agents[0];
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    await user.type(await screen.findByLabelText(t('agentName')), 'Bia');
    await user.type(screen.getByLabelText(t('agentRole')), 'revisão');
    const model = screen.getByLabelText(t('agentModel'), { exact: false });
    await waitFor(() => expect(model).toBeEnabled());
    await user.type(model, 'gpt-fake');
    await user.selectOptions(screen.getByLabelText(t('agentApprovalLevel')), 'always');
    await user.click(screen.getByRole('button', { name: t('agentCreate') }));

    expect(client.createAgent).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Bia',
        role: 'revisão',
        providers: [{ account_id: 'acc-1', model: 'gpt-fake' }],
        approval_level: 'always',
        maestro_enabled: false,
      }),
      expect.any(String),
    );
    expect(await screen.findByText('Bia')).toBeInTheDocument();
    expect(screen.getByText(`revisão · ${t('agentStatusActive')}`)).toBeInTheDocument();
    expect(screen.getByLabelText(t('agentName'))).toHaveValue('');
  });

  it('exige escolha explícita no catálogo de vários modelos e não a reaproveita em outra conta', async () => {
    const user = userEvent.setup();
    const accounts = [anAccount(), anAccount({ id: 'acc-2', key: 'codex/work', label: 'work' })];
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => accounts,
      listProviderModels: async () => [
        { id: 'review', label: 'Codex Auto Review' },
        { id: 'chat', label: 'Chat' },
      ],
      createAgent: async () => anAgent(),
    });
    render(<AgentsScreen client={client} t={t} />);
    await user.type(await screen.findByLabelText(t('agentName')), 'Bia');
    await screen.findByRole('option', { name: 'Codex Auto Review' });
    const create = screen.getByRole('button', { name: t('agentCreate') });
    const modelPicker = () => screen.getByRole('combobox', { name: t('agentModel') });
    expect(modelPicker()).toHaveValue('');
    expect(create).toBeDisabled();
    fireEvent.submit(create.closest('form') as HTMLFormElement);
    expect(client.createAgent).not.toHaveBeenCalled();
    await user.selectOptions(modelPicker(), 'chat');
    expect(create).toBeEnabled();
    await user.selectOptions(screen.getByLabelText(t('agentProviderAccount')), 'acc-2');
    await screen.findByRole('option', { name: 'Codex Auto Review' });
    expect(modelPicker()).toHaveValue('');
    expect(create).toBeDisabled();
    await user.selectOptions(modelPicker(), 'chat');
    await user.click(create);
    expect(client.createAgent).toHaveBeenCalledWith(
      expect.objectContaining({ providers: [{ account_id: 'acc-2', model: 'chat' }] }),
      expect.any(String),
    );
  });

  it('ignora um catálogo atrasado da conta anterior e aceita a opção única da atual', async () => {
    const user = userEvent.setup();
    const accounts = [anAccount(), anAccount({ id: 'acc-2', key: 'codex/work', label: 'work' })];
    let resolveOld: (value: { id: string; label: string }[]) => void = () => {};
    const oldCatalog = new Promise<{ id: string; label: string }[]>((resolve) => {
      resolveOld = resolve;
    });
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => accounts,
      listProviderModels: async (id) => (id === 'acc-1' ? oldCatalog : [{ id: 'chat', label: 'Fresh model' }]),
    });
    render(<AgentsScreen client={client} t={t} />);
    await waitFor(() => expect(client.listProviderModels).toHaveBeenCalledWith('acc-1'));
    await user.selectOptions(screen.getByLabelText(t('agentProviderAccount')), 'acc-2');
    await screen.findByRole('option', { name: 'Fresh model' });
    await act(async () => resolveOld([{ id: 'old', label: 'Old model' }]));
    expect(screen.getByRole('combobox', { name: t('agentModel') })).toHaveValue('chat');
    expect(screen.queryByRole('option', { name: 'Old model' })).not.toBeInTheDocument();
  });

  it('liga o Maestro de um agente Codex', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listAgents: async () => [anAgent()],
      listProviderAccounts: async () => [anAccount()],
      updateAgent: async (_id, input) => anAgent({ maestro_enabled: input.maestro_enabled }),
    });
    render(<AgentsScreen client={client} t={t} />);
    const item = (await screen.findByText('Ana')).closest('li') as HTMLElement;
    await user.click(within(item).getByRole('button', { name: t('agentMaestroLink') }));
    expect(client.updateAgent).toHaveBeenCalledWith('agent-1', expect.objectContaining({ maestro_enabled: true }));
  });

  it('pausa todos e mostra a falha', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listAgents: async () => [anAgent({ paused: true })],
      listProviderAccounts: async () => [anAccount()],
      pauseAll: async () => Promise.reject(new Error('store locked')),
    });
    render(<AgentsScreen client={client} t={t} />);
    expect(await screen.findByText(`pesquisa · ${t('agentStatusPaused')}`)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('agentPauseAll') }));
    expect(await screen.findByText('store locked')).toBeInTheDocument();
  });

  it('mostra o erro de carregamento', async () => {
    render(
      <AgentsScreen
        client={fakeClient({
          listAgents: async () => Promise.reject(new Error('offline')),
          listProviderAccounts: async () => [],
        })}
        t={t}
      />,
    );
    expect(await screen.findByText('offline')).toBeInTheDocument();
  });
});

describe('AgentsScreen rascunho por descrição (#123)', () => {
  it('gera prévia editável e só cria depois da confirmação com chave idempotente', async () => {
    const user = userEvent.setup();
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [
        anAccount({ id: 'acc-1', key: 'codex/default', kind: 'codex', label: 'default' }),
      ],
      listProviderModels: async () => [{ id: 'gpt-fake', label: 'GPT Fake' }],
      draftAgent: async () => ({
        name: 'Revisor',
        role: 'revisão de código',
        instructions: 'Revise os diffs.',
        token_limit_month: 500000,
        approval_level: 'sensitive',
        run_on: 'pc',
        suggested_model: 'gpt-fake',
        needs: [],
        complete: true,
      }),
      createAgent: async () => anAgent({ name: 'Revisor' }),
    });
    render(<AgentsScreen client={client} t={t} />);
    const form = () => screen.getByLabelText(t('agentDescribeLabel')).closest('form') as HTMLFormElement;
    await user.type(await screen.findByLabelText(t('agentDescribeLabel')), 'um revisor de código que pede aprovação');
    await user.click(screen.getByRole('button', { name: t('agentDraftAction') }));
    expect(client.draftAgent).toHaveBeenCalledWith('um revisor de código que pede aprovação');
    expect(await screen.findByText(t('agentDraftPreview'))).toBeInTheDocument();
    expect(screen.getByLabelText(t('agentName'))).toHaveValue('Revisor');
    expect(screen.getByLabelText(t('agentRole'))).toHaveValue('revisão de código');
    // Nada foi persistido só por gerar o rascunho.
    expect(client.createAgent).not.toHaveBeenCalled();
    // Edição manual da prévia é preservada e a criação envia a chave idempotente.
    await user.clear(screen.getByLabelText(t('agentName')));
    await user.type(screen.getByLabelText(t('agentName')), 'Revisor 2');
    const create = within(form()).getByRole('button', { name: t('agentCreate') });
    await waitFor(() => expect(create).toBeEnabled());
    await user.click(create);
    await waitFor(() => expect(client.createAgent).toHaveBeenCalledTimes(1));
    expect(client.createAgent).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Revisor 2', approval_level: 'sensitive' }),
      expect.any(String),
    );
  });
});

describe('AgentsScreen prévia do rascunho traduzida (#439)', () => {
  const rawNotes = [
    'approval stays sensitive: trusted mode is never granted from text',
    'tools, connectors and grants are never derived from the description; choose them explicitly before saving',
  ];

  async function previewIn(locale: 'pt-BR' | 'en' | 'es', draft: Record<string, unknown>) {
    const user = userEvent.setup();
    const tl = tr(locale);
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [anAccount()],
      listProviderModels: async () => [{ id: 'gpt-fake', label: 'GPT Fake' }],
      draftAgent: async () => ({
        name: '',
        role: '',
        instructions: 'x',
        token_limit_month: 0,
        approval_level: 'sensitive',
        run_on: 'pc',
        complete: false,
        ...draft,
      }),
    });
    render(<AgentsScreen client={client} t={tl} />);
    await user.type(await screen.findByLabelText(tl('agentDescribeLabel')), 'um agente qualquer');
    await user.click(screen.getByRole('button', { name: tl('agentDraftAction') }));
    return {
      tl,
      preview: (await screen.findByText(tl('agentDraftPreview'))).closest('output') as HTMLElement,
    };
  }

  it.each(['pt-BR', 'en', 'es'] as const)(
    'em %s mostra campos e avisos traduzidos, nunca o código nem a frase em inglês',
    async (locale) => {
      const { tl, preview } = await previewIn(locale, {
        needs: ['name', 'budget', 'model', 'campo_novo'],
        notes: rawNotes,
        note_codes: ['trusted_not_granted', 'grants_explicit', 'aviso_novo'],
      });
      const text = preview.textContent ?? '';
      expect(text).toContain(
        `${tl('agentName')}, ${tl('agentTokenLimit')}, ${tl('agentModel')}, ${tl('agentDraftNeedUnknown')}`,
      );
      expect(text).toContain(tl('agentDraftNoteTrustedNotGranted'));
      expect(text).toContain(tl('agentDraftNoteGrantsExplicit'));
      expect(text).toContain(tl('agentDraftNoteUnknown'));
      expect(text).not.toContain('campo_novo');
      expect(text).not.toContain('aviso_novo');
      for (const raw of rawNotes) expect(text).not.toContain(raw);
    },
  );

  it('em PT-BR não aparece name, budget, model nem frase em inglês', async () => {
    const { preview } = await previewIn('pt-BR', {
      needs: ['name', 'budget', 'model'],
      notes: rawNotes,
      note_codes: ['trusted_not_granted', 'grants_explicit'],
    });
    const text = preview.textContent ?? '';
    expect(text).not.toMatch(/\b(name|budget|model)\b/);
    expect(text).not.toMatch(/\b(never|stays|derived|trusted|tools)\b/i);
  });

  it('API antiga, com notes e sem note_codes: mostra o aviso genérico traduzido, não o inglês', async () => {
    const { tl, preview } = await previewIn('pt-BR', {
      needs: ['name'],
      notes: rawNotes,
    });
    expect(preview.textContent).toContain(tl('agentDraftNoteUnknown'));
    expect(preview.textContent).not.toContain(rawNotes[0]);
  });
});

describe('AgentsScreen chave de criação (#123)', () => {
  it('mantém a chave ao repetir a mesma criação e usa outra na criação seguinte', async () => {
    const user = userEvent.setup();
    const keys: (string | undefined)[] = [];
    const names: string[] = [];
    const client = fakeClient({
      listAgents: async () => [],
      listProviderAccounts: async () => [anAccount()],
      listProviderModels: async () => [{ id: 'gpt-fake', label: 'GPT Fake' }],
      createAgent: async (input, key) => {
        keys.push(key);
        names.push(input.name);
        // A primeira resposta se perde: o daemon pode ter gravado o agente.
        if (keys.length === 1) throw new Error('offline');
        return anAgent({ name: input.name });
      },
    });
    render(<AgentsScreen client={client} t={t} />);
    const name = await screen.findByLabelText(t('agentName'));
    const create = screen.getByRole('button', { name: t('agentCreate') });
    await user.type(name, 'Bia');
    await waitFor(() => expect(create).toBeEnabled());
    await user.click(create);
    expect(await screen.findByText('offline')).toBeInTheDocument();
    await user.click(create);
    await waitFor(() => expect(name).toHaveValue(''));
    await user.type(name, 'Caio');
    await user.click(create);
    await waitFor(() => expect(keys).toHaveLength(3));

    expect(names).toEqual(['Bia', 'Bia', 'Caio']);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });
});

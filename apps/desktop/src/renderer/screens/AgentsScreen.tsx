import { useCallback, useEffect, useState, type FormEvent } from 'react';
import type {
  Agent,
  ProviderAccount,
  ProviderAccountInput,
  ProviderKindDescriptor,
  ProviderModel,
  AgentDraft,
} from '@calango/sdk-ts';
import { useOperationKey } from '../useOperationKey';
import { usePoll } from '../usePoll';
import type { MessageKey } from '../i18n';
import type { ScreenProps } from './props';
import { Button, Card, Field, Input, PageHeader, Select, Textarea } from '@';

const DEFAULT_LABEL = 'default';

export function AgentsScreen({ client, t }: ScreenProps) {
  const load = useCallback(async () => {
    const [agents, accounts] = await Promise.all([client.listAgents(), client.listProviderAccounts()]);
    return { agents, accounts };
  }, [client]);
  const { data, error, refresh } = usePoll(load, 5_000);
  const agents = data?.agents ?? [];
  const accounts = data?.accounts ?? [];

  const [actionError, setActionError] = useState<string | null>(null);
  const [maestroBusyAgent, setMaestroBusyAgent] = useState<string | null>(null);
  const [capacityBusy, setCapacityBusy] = useState<string | null>(null);
  const [editingAgent, setEditingAgent] = useState<string | null>(null);

  async function refreshCapacity(accountId: string) {
    setActionError(null);
    setCapacityBusy(accountId);
    try {
      await client.refreshProviderCapacity(accountId);
      refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setCapacityBusy(null);
    }
  }

  async function toggleAgentMaestro(agent: Agent) {
    setActionError(null);
    setMaestroBusyAgent(agent.id);
    try {
      await client.updateAgent(agent.id, {
        name: agent.name,
        role: agent.role || undefined,
        instructions: agent.instructions || undefined,
        providers: agent.providers.map(({ account_id, model }) => ({ account_id, model })),
        reasoning_effort: agent.reasoning_effort || undefined,
        run_on: agent.run_on,
        token_limit_month: agent.token_limit_month,
        approval_level: agent.approval_level,
        maestro_enabled: !agent.maestro_enabled,
        capacity_routing: agent.capacity_routing,
      });
      refresh();
    } catch (err) {
      setActionError(err instanceof Error ? err.message : String(err));
    } finally {
      setMaestroBusyAgent(null);
    }
  }

  return (
    <section className="flex flex-col gap-md" aria-busy={data === null && error === null}>
      <PageHeader
        title={t('navAgents')}
        actions={
          <>
            <Button
              variant="ghost"
              onClick={() => {
                setActionError(null);
                void client
                  .pauseAll()
                  .then(refresh)
                  .catch((err) => setActionError(err instanceof Error ? err.message : String(err)));
              }}
            >
              {t('agentPauseAll')}
            </Button>
            <Button
              variant="ghost"
              onClick={() => {
                setActionError(null);
                void client
                  .resumeAll()
                  .then(refresh)
                  .catch((err) => setActionError(err instanceof Error ? err.message : String(err)));
              }}
            >
              {t('agentResumeAll')}
            </Button>
          </>
        }
      />
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {actionError && (
        <p className="error" role="alert">
          {actionError}
        </p>
      )}

      <div className="grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] items-start gap-md">
        <Card title={t('agentCreate')}>
          <AgentForm accounts={accounts} onCreated={refresh} client={client} t={t} />
        </Card>
        <Card title={t('accountCreate')}>
          <AccountForm onCreated={refresh} client={client} t={t} />
          {accounts.length > 0 && (
            <ul className="list">
              {accounts.map((account) => (
                <li key={account.id}>
                  <span>{account.key}</span>
                  <span className="muted">{account.setup}</span>
                  <AccountCapacity account={account} t={t} />
                  {account.kind === 'codex' && account.label !== DEFAULT_LABEL && (
                    <button
                      type="button"
                      disabled={capacityBusy !== null || account.capacity?.reason === 'monitor_disabled'}
                      onClick={() => void refreshCapacity(account.id)}
                    >
                      {capacityBusy === account.id ? t('commonLoading') : t('capacityRefresh')}
                    </button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <Card>
        {agents.length === 0 ? (
          <p className="muted">{t('agentEmpty')}</p>
        ) : (
          <ul className="list">
            {agents.map((agent: Agent) => {
              const hasCodex = agent.providers.some((provider) => provider.account?.startsWith('codex/'));
              return (
                <li key={agent.id}>
                  <span>{agent.name}</span>
                  <span className="muted">
                    {agent.role ? `${agent.role} · ` : ''}
                    {t(agent.paused ? 'agentStatusPaused' : 'agentStatusActive')}
                  </span>
                  <span className="muted">
                    {t('routingOrder')}:{' '}
                    {agent.providers.map((provider) => provider.account ?? provider.account_id).join(' → ')}
                  </span>
                  {agent.capacity_routing && <span className="muted">{t('routingStrict')}</span>}
                  <button type="button" onClick={() => setEditingAgent(agent.id)}>
                    {t('routingEdit')}
                  </button>
                  {editingAgent === agent.id && (
                    <AgentRoutingEditor
                      key={agent.id}
                      agent={agent}
                      accounts={accounts}
                      client={client}
                      t={t}
                      onClose={() => setEditingAgent(null)}
                      onSaved={() => {
                        setEditingAgent(null);
                        refresh();
                      }}
                    />
                  )}
                  {hasCodex && (
                    <Button
                      variant="ghost"
                      onClick={() => void toggleAgentMaestro(agent)}
                      disabled={maestroBusyAgent !== null || agent.capacity_routing === true}
                    >
                      {maestroBusyAgent === agent.id
                        ? t('commonLoading')
                        : t(agent.maestro_enabled ? 'agentMaestroUnlink' : 'agentMaestroLink')}
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Card>
    </section>
  );
}

function AgentRoutingEditor({
  agent,
  accounts,
  client,
  t,
  onClose,
  onSaved,
}: ScreenProps & {
  agent: Agent;
  accounts: ProviderAccount[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const [chain, setChain] = useState(() => agent.providers.map(({ account_id, model }) => ({ account_id, model })));
  const [strict, setStrict] = useState(agent.capacity_routing === true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const unused = accounts.filter((account) => !chain.some((entry) => entry.account_id === account.id));

  function move(index: number, delta: number) {
    setChain((current) => {
      const next = [...current];
      const other = index + delta;
      if (other < 0 || other >= next.length) return current;
      [next[index], next[other]] = [next[other], next[index]];
      return next;
    });
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await client.updateAgent(agent.id, {
        name: agent.name,
        role: agent.role || undefined,
        instructions: agent.instructions || undefined,
        providers: chain,
        reasoning_effort: agent.reasoning_effort || undefined,
        run_on: agent.run_on,
        token_limit_month: agent.token_limit_month,
        approval_level: agent.approval_level,
        maestro_enabled: agent.maestro_enabled,
        capacity_routing: strict,
      });
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="form" onSubmit={(event) => void save(event)}>
      <p className="muted">{t('routingOrder')}</p>
      {chain.map((entry, index) => {
        const account = accounts.find((item) => item.id === entry.account_id);
        return (
          <div key={entry.account_id}>
            <span>
              {index + 1}. {account?.key ?? entry.account_id}
            </span>
            {account && <AccountCapacity account={account} t={t} />}
            <label>
              {t('agentModel')}
              <input
                value={entry.model}
                required
                onChange={(event) => {
                  const model = event.target.value;
                  setChain((current) =>
                    current.map((item, position) => (position === index ? { ...item, model } : item)),
                  );
                }}
              />
            </label>
            <div className="actions">
              <button type="button" disabled={busy || index === 0} onClick={() => move(index, -1)}>
                {t('routingUp')}
              </button>
              <button type="button" disabled={busy || index === chain.length - 1} onClick={() => move(index, 1)}>
                {t('routingDown')}
              </button>
              <button
                type="button"
                disabled={busy || chain.length === 1}
                onClick={() => setChain((current) => current.filter((_, position) => position !== index))}
              >
                {t('routingRemove')}
              </button>
            </div>
          </div>
        );
      })}
      {unused.length > 0 && chain.length < 8 && (
        <label>
          {t('routingAdd')}
          <select
            value=""
            disabled={busy}
            onChange={(event) => {
              const accountId = event.target.value;
              if (accountId) {
                setChain((current) => [...current, { account_id: accountId, model: current[0].model }]);
              }
            }}
          >
            <option value="" disabled>
              —
            </option>
            {unused.map((account) => (
              <option key={account.id} value={account.id}>
                {account.key}
              </option>
            ))}
          </select>
        </label>
      )}
      <label className="check-label">
        <input
          type="checkbox"
          checked={strict}
          disabled={busy || agent.maestro_enabled}
          onChange={(event) => setStrict(event.target.checked)}
        />
        {t('routingStrict')}
      </label>
      <p className="muted">{t('routingStrictNote')}</p>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <button type="submit" disabled={busy}>
          {t('routingSave')}
        </button>
        <button type="button" disabled={busy} onClick={onClose}>
          {t('routingCancel')}
        </button>
      </div>
    </form>
  );
}

const DRAFT_NEED_KEYS = {
  name: 'agentName',
  budget: 'agentTokenLimit',
  model: 'agentModel',
} as const satisfies Record<string, MessageKey>;

const DRAFT_NOTE_KEYS = {
  trusted_not_granted: 'agentDraftNoteTrustedNotGranted',
  grants_explicit: 'agentDraftNoteGrantsExplicit',
} as const satisfies Record<string, MessageKey>;

// Os códigos vêm da API em inglês técnico (name, budget, model): a tela nunca mostra o identificador.
function draftNeedLabel(code: string, t: ScreenProps['t']): string {
  return Object.hasOwn(DRAFT_NEED_KEYS, code)
    ? t(DRAFT_NEED_KEYS[code as keyof typeof DRAFT_NEED_KEYS])
    : t('agentDraftNeedUnknown');
}

// `note_codes` é o contrato estável; sem ele (API antiga) há avisos em `notes` mas nenhum código, e o texto
// genérico traduzido ocupa o lugar do texto em inglês.
function draftNoteTexts(draft: AgentDraft, t: ScreenProps['t']): string[] {
  const codes = draft.note_codes ?? [];
  if (codes.length === 0) {
    return draft.notes !== undefined && draft.notes.length > 0 ? [t('agentDraftNoteUnknown')] : [];
  }
  return codes.map((code) =>
    Object.hasOwn(DRAFT_NOTE_KEYS, code)
      ? t(DRAFT_NOTE_KEYS[code as keyof typeof DRAFT_NOTE_KEYS])
      : t('agentDraftNoteUnknown'),
  );
}

function AccountCapacity({ account, t }: { account: ProviderAccount; t: ScreenProps['t'] }) {
  const capacity = account.capacity;
  if (!capacity) return <span className="muted">{t('capacityUnknown')}</span>;
  const status = (() => {
    switch (capacity.status) {
      case 'LIVE':
      case 'CACHED':
        return t('capacityObserved');
      case 'UNSUPPORTED':
        return t('capacityUnsupported');
      case 'ERROR':
        return t('capacityError');
      case 'STALE':
        return t('capacityStale');
      case 'RATE_LIMITED':
        return t('capacityRateLimited');
      default:
        return t('capacityUnknown');
    }
  })();
  return (
    <div>
      <span className="muted">
        {t('capacityLabel')}: {status}
      </span>
      {capacity.reason === 'monitor_disabled' && <p className="muted">{t('capacityDisabled')}</p>}
      {capacity.reason === 'shared_home' && <p className="muted">{t('capacitySharedHome')}</p>}
      {capacity.reason === 'identity_unverified' && <p className="muted">{t('capacityIdentity')}</p>}
      {capacity.reason === 'auth_required' && <p className="muted">{t('capacityAuthRequired')}</p>}
      {capacity.reason === 'lease_reconciliation_required' && <p className="muted">{t('capacityReconcile')}</p>}
      {capacity.observed_at && (
        <p className="muted">
          {t('capacityUpdated')}: {new Date(capacity.observed_at).toLocaleString()} · {capacity.source}
        </p>
      )}
      {capacity.windows.map((window) => (
        <p className="muted" key={`${window.group}/${window.kind}`}>
          {window.kind}:{' '}
          {window.remaining_percent === undefined
            ? t('capacityUnknown')
            : `${window.remaining_percent.toFixed(0)}% ${t('capacityRemaining')}`}
          {window.reset_at && ` · ${t('capacityReset')}: ${new Date(window.reset_at).toLocaleString()}`}
        </p>
      ))}
    </div>
  );
}

function AccountForm({ client, t, onCreated }: ScreenProps & { onCreated: () => void }) {
  const [kinds, setKinds] = useState<ProviderKindDescriptor[]>([]);
  const [kind, setKind] = useState('');
  const [catalogError, setCatalogError] = useState<string | null>(null);
  const [catalogLoading, setCatalogLoading] = useState(true);
  const selectedKind = kinds.find((entry) => entry.kind === kind);
  const requiresKey = selectedKind?.auth_kind === 'api_key';
  const [label, setLabel] = useState(DEFAULT_LABEL);
  const [secret, setSecret] = useState('');
  // Keep only confirmed public account metadata in memory, never another copy of its key.
  const [pending, setPending] = useState<{ client: ScreenProps['client']; account: ProviderAccount } | null>(null);
  const retryAccount =
    pending?.client === client && pending.account.kind === kind && pending.account.label === label
      ? pending.account
      : null;
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    setCatalogLoading(true);
    setCatalogError(null);
    setKinds([]);
    setKind('');
    setSecret('');
    setPending(null);
    setFormError(null);
    void client
      .listProviderKinds()
      .then((entries) => {
        if (!active) return;
        setKinds(entries);
        setKind((entries.find((entry) => entry.kind === 'codex') ?? entries[0])?.kind ?? '');
      })
      .catch((err: unknown) => {
        if (active) setCatalogError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (active) setCatalogLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !selectedKind) return;
    setBusy(true);
    setFormError(null);
    try {
      let account = retryAccount;
      if (account) {
        // A label may have been deleted/recreated since the first attempt.
        const accounts = await client.listProviderAccounts();
        const current = accounts.find((entry) => entry.id === account?.id);
        if (
          !current ||
          current.kind !== kind ||
          current.label !== label ||
          current.secret_item !== account.secret_item
        ) {
          setPending(null);
          setSecret('');
          throw new Error(t('accountVaultDestinationMissing'));
        }
      } else {
        account = await client.createProviderAccount({ kind: kind as ProviderAccountInput['kind'], label });
      }
      if (requiresKey) {
        if (account.kind !== kind || account.label !== label || !account.secret_item) {
          throw new Error(t('accountVaultDestinationMissing'));
        }
        setPending({ client, account });
        try {
          await client.setVaultSecret(account.secret_item, secret);
        } catch {
          // A vault/network diagnostic must never echo the submitted credential.
          setFormError(t('webErrorGeneric'));
          return;
        }
        setSecret('');
        setPending(null);
      }
      onCreated();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('accountKind')}>
        <Select
          value={kind}
          disabled={busy || catalogLoading || kinds.length === 0}
          onChange={(event) => {
            setKind(event.target.value);
            setPending(null);
            setFormError(null);
            setSecret('');
          }}
        >
          {kinds.map((entry) => (
            <option key={entry.kind} value={entry.kind}>
              {entry.display_name}
            </option>
          ))}
        </Select>
        {catalogLoading && <span className="muted">{t('commonLoading')}</span>}
        {!catalogLoading && kinds.length === 0 && !catalogError && (
          <span className="muted">{t('accountNoProviders')}</span>
        )}
        {catalogError && (
          <p className="error" role="alert">
            {catalogError}
          </p>
        )}
      </Field>
      <Field label={t('accountLabel')}>
        <Input
          value={label}
          disabled={busy}
          onChange={(event) => {
            setLabel(event.target.value);
            setPending(null);
            setFormError(null);
            setSecret('');
          }}
          required
          pattern="[a-z0-9][a-z0-9-]{0,31}"
        />
      </Field>
      {requiresKey ? (
        <Field label={t('accountApiKey')}>
          <Input
            type="password"
            value={secret}
            onChange={(event) => setSecret(event.target.value)}
            required
            autoComplete="off"
            disabled={busy}
          />
        </Field>
      ) : selectedKind ? (
        <p className="muted">{t('accountCliNote')}</p>
      ) : null}
      <p className="muted">{t('accountSecretNote')}</p>
      {formError && (
        <p className="error" role="alert">
          {formError}
        </p>
      )}
      <Button type="submit" disabled={busy || !selectedKind}>
        {retryAccount ? t('commonRetry') : t('accountCreate')}
      </Button>
    </form>
  );
}

function AgentForm({
  client,
  t,
  accounts,
  onCreated,
}: ScreenProps & { accounts: ProviderAccount[]; onCreated: () => void }) {
  const [name, setName] = useState('');
  const [role, setRole] = useState('');
  const [instructions, setInstructions] = useState('');
  const [accountId, setAccountId] = useState('');
  const [model, setModel] = useState('');
  const [tokenLimit, setTokenLimit] = useState(1_000_000);
  const [runOn, setRunOn] = useState<'auto' | 'pc' | 'vps'>('auto');
  const [approvalLevel, setApprovalLevel] = useState<'always' | 'sensitive' | 'trusted'>('sensitive');
  const [maestroEnabled, setMaestroEnabled] = useState(false);
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [description, setDescription] = useState('');
  const [draft, setDraft] = useState<AgentDraft | null>(null);
  const [drafting, setDrafting] = useState(false);
  const creation = useOperationKey();
  const [catalog, setCatalog] = useState<{
    accountId: string;
    client: ScreenProps['client'];
    models: ProviderModel[];
  } | null>(null);

  useEffect(() => {
    if (accountId === '' && accounts[0]) {
      setAccountId(accounts[0].id);
    }
  }, [accountId, accounts]);
  const selectedAccount = accounts.find((account) => account.id === accountId);
  const catalogReady = catalog !== null && catalog.accountId === accountId && catalog.client === client;
  const models = catalogReady ? catalog.models : [];
  const canSubmit =
    selectedAccount !== undefined &&
    catalogReady &&
    model.trim() !== '' &&
    (models.length === 0 || models.some((entry) => entry.id === model));

  // The catalog is the provider CLI's own list. An empty answer keeps the free
  // field so accounts without a catalog (or an offline probe) still work.
  useEffect(() => {
    let active = true;
    setModel('');
    if (!accountId) {
      return () => {
        active = false;
      };
    }
    client
      .listProviderModels(accountId)
      .then((list) => {
        if (active) {
          setCatalog({ accountId, client, models: list });
          setModel(list.length === 1 ? (list[0]?.id ?? '') : '');
        }
      })
      .catch(() => {
        if (active) {
          setCatalog({ accountId, client, models: [] });
        }
      });
    return () => {
      active = false;
    };
  }, [accountId, client]);

  async function requestDraft() {
    const text = description.trim();
    if (text === '' || drafting) return;
    setDrafting(true);
    setFormError(null);
    try {
      const next = await client.draftAgent(text);
      setDraft(next);
      // Preenche a prévia editável; nunca eleva privilégio pelo texto.
      if (next.name) setName(next.name);
      if (next.role) setRole(next.role);
      if (next.instructions) setInstructions(next.instructions);
      if (next.token_limit_month > 0) setTokenLimit(next.token_limit_month);
      setRunOn(next.run_on);
      if (next.approval_level === 'always' || next.approval_level === 'sensitive') {
        setApprovalLevel(next.approval_level);
      }
      if (next.suggested_model) setModel(next.suggested_model);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setDrafting(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !canSubmit) return;
    setBusy(true);
    setFormError(null);
    try {
      const input = {
        name,
        role: role || undefined,
        instructions: instructions || undefined,
        providers: [{ account_id: accountId, model }],
        token_limit_month: tokenLimit,
        run_on: runOn,
        approval_level: approvalLevel,
        maestro_enabled: selectedAccount?.kind === 'codex' && maestroEnabled,
      };
      await client.createAgent(input, creation.keyFor(input));
      creation.finish();
      setName('');
      setRole('');
      setInstructions('');
      onCreated();
      setMaestroEnabled(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  if (accounts.length === 0) {
    return <p className="muted">{t('agentNeedsAccount')}</p>;
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('agentDescribeLabel')} hint={t('agentDescribeHint')}>
        <Textarea
          aria-label={t('agentDescribeLabel')}
          value={description}
          onChange={(event) => setDescription(event.target.value)}
          rows={2}
          placeholder={t('agentDescribePlaceholder')}
        />
      </Field>
      <Button
        type="button"
        variant="ghost"
        disabled={drafting || description.trim() === ''}
        onClick={() => void requestDraft()}
      >
        {drafting ? t('commonLoading') : t('agentDraftAction')}
      </Button>
      {draft !== null && (
        <output className="block rounded-md border border-line bg-paper p-sm">
          <p className="m-0 font-body text-[13px] text-ink">{t('agentDraftPreview')}</p>
          {draft.needs !== undefined && draft.needs.length > 0 && (
            <p className="muted">
              {t('agentDraftNeeds')}: {[...new Set(draft.needs.map((code) => draftNeedLabel(code, t)))].join(', ')}
            </p>
          )}
          {draftNoteTexts(draft, t).map((text, index) => (
            // O texto cru de `notes` vem em inglês: a tela mostra só o texto traduzido do código.
            <p className="muted" key={`${index}-${text}`}>
              {text}
            </p>
          ))}
        </output>
      )}
      <Field label={t('agentName')}>
        <Input value={name} onChange={(event) => setName(event.target.value)} required />
      </Field>
      <Field label={t('agentRole')}>
        <Input value={role} onChange={(event) => setRole(event.target.value)} />
      </Field>
      <Field label={t('agentInstructions')}>
        <Textarea value={instructions} onChange={(event) => setInstructions(event.target.value)} rows={3} />
      </Field>
      <Field label={t('agentProviderAccount')}>
        <Select
          value={accountId}
          onChange={(event) => {
            setModel('');
            setCatalog(null);
            setAccountId(event.target.value);
          }}
          required
        >
          <option value="" disabled>
            —
          </option>
          {accounts.map((account) => (
            <option key={account.id} value={account.id}>
              {account.key}
            </option>
          ))}
        </Select>
      </Field>
      {models.length > 0 ? (
        <Field label={t('agentModel')}>
          <Select value={model} onChange={(event) => setModel(event.target.value)} required>
            <option value="" disabled>
              —
            </option>
            {models.map((entry) => (
              <option key={entry.id} value={entry.id}>
                {entry.label || entry.id}
              </option>
            ))}
          </Select>
        </Field>
      ) : (
        <Field label={t('agentModel')} hint={t('agentModelManual')}>
          <Input value={model} onChange={(event) => setModel(event.target.value)} disabled={!catalogReady} required />
        </Field>
      )}
      <Field label={t('agentTokenLimit')}>
        <Input
          type="number"
          min={1}
          value={tokenLimit}
          onChange={(event) => setTokenLimit(Number(event.target.value))}
          required
        />
      </Field>
      <Field label={t('agentRunOn')}>
        <Select value={runOn} onChange={(event) => setRunOn(event.target.value as 'auto' | 'pc' | 'vps')}>
          <option value="auto">{t('runOnAuto')}</option>
          <option value="pc">{t('runOnPc')}</option>
          <option value="vps">{t('runOnVps')}</option>
        </Select>
      </Field>
      <Field label={t('agentApprovalLevel')}>
        <Select
          value={approvalLevel}
          onChange={(event) => setApprovalLevel(event.target.value as 'always' | 'sensitive' | 'trusted')}
        >
          <option value="always">{t('approvalAlways')}</option>
          <option value="sensitive">{t('approvalSensitive')}</option>
          <option value="trusted">{t('approvalTrusted')}</option>
        </Select>
      </Field>
      {selectedAccount?.kind === 'codex' && (
        <>
          <label className="check-label">
            <input
              type="checkbox"
              checked={maestroEnabled}
              onChange={(event) => setMaestroEnabled(event.target.checked)}
            />
            {t('agentMaestroLink')}
          </label>
          <p className="muted">{t('agentMaestroDescription')}</p>
        </>
      )}
      {formError && (
        <p className="error" role="alert">
          {formError}
        </p>
      )}
      <Button type="submit" disabled={busy || !canSubmit}>
        {t('agentCreate')}
      </Button>
    </form>
  );
}

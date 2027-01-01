import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import type { Conversation, Message, Run } from '@calango/sdk-ts';
import { Badge, Button, Card, Field, Input, PageHeader, Select, Textarea, cn } from '@calango/ui';
import type { BadgeProps } from '@calango/ui';
import { webClient } from '../api';
import { useConnection, useStreamEvents } from '../connection';
import { isMessage, isRun, upsertMessage } from '../events';
import { errorKey } from '../errors';
import {
  createPrefsQueue,
  forgetLocalPrefs,
  migrateLocalPrefs,
  organizeConversations,
  type ConversationPrefs,
} from '../conversationOrganization';
import { useI18n, type MessageKey } from '../i18n';
import { useResource } from '../useResource';

type RunStatus = NonNullable<Run['status']>;

const RUN_STATUS_KEY: Record<RunStatus, MessageKey> = {
  queued: 'runQueued',
  running: 'runRunning',
  waiting_approval: 'runWaitingApproval',
  done: 'runDone',
  failed: 'runFailed',
  stopped: 'runStopped',
};

const RUN_TONE: Record<RunStatus, NonNullable<BadgeProps['tone']>> = {
  queued: 'neutral',
  running: 'warn',
  waiting_approval: 'postit',
  done: 'ok',
  failed: 'danger',
  stopped: 'neutral',
};

const AUTHOR_KEY: Record<Message['author_kind'], MessageKey> = {
  person: 'conversationAuthorPerson',
  agent: 'conversationAuthorAgent',
  system: 'conversationAuthorSystem',
};

const TERMINAL: Partial<Record<RunStatus, true>> = { done: true, failed: true, stopped: true };

// The daemon answers a failed run with a stable error code, not a sentence. The product
// translates it, so an internal message never reaches the screen.
const RUN_ERROR_KEY: Record<string, MessageKey> = {
  interrupted: 'webRunErrorInterrupted',
  agent_paused: 'webRunErrorAgentPaused',
  budget_exceeded: 'webRunErrorBudgetExceeded',
  provider_error: 'webRunErrorProviderError',
  harness_signed_out: 'webRunErrorHarnessSignedOut',
  harness_not_installed: 'runErrorHarnessNotInstalled',
  store_error: 'webRunErrorStoreError',
  no_provider: 'webRunErrorNoProvider',
  maestro_unavailable: 'webRunErrorMaestroUnavailable',
};

// A lista vem do daemon em páginas e já filtrada pela busca (título ou nome do agente, #431).
const CONVERSATION_PAGE_SIZE = 50;
const SEARCH_DEBOUNCE_MS = 300;

export function ConversationsScreen() {
  const { t } = useI18n();
  const { epoch } = useConnection();
  const client = useMemo(() => webClient(), []);
  // `search` é o texto já enviado ao daemon (depois de uma pausa na digitação) e `pages`
  // quantas páginas o usuário já pediu; a atualização periódica recarrega todas elas.
  const [view, setView] = useState({ search: '', pages: 1 });
  const load = useCallback(async () => {
    const loadPages = async () => {
      const items: Conversation[] = [];
      let cursor: string | undefined;
      for (let page = 0; page < view.pages; page += 1) {
        const result = await client.listConversationPage({
          query: view.search,
          limit: CONVERSATION_PAGE_SIZE,
          cursor,
        });
        items.push(...(result.items ?? []));
        cursor = result.nextCursor;
        if (cursor === undefined) break;
      }
      return { items, nextCursor: cursor };
    };
    const [conversationPages, agents] = await Promise.all([loadPages(), client.listAgents()]);
    return {
      conversations: conversationPages.items,
      nextCursor: conversationPages.nextCursor,
      agents: agents ?? [],
    };
  }, [client, view]);
  const { data, loading, error, refresh, setData } = useResource(load, [client, epoch, view], 15_000);
  const [selected, setSelected] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const createPanelId = useId();
  const [query, setQuery] = useState('');
  const [showArchived, setShowArchived] = useState(false);
  const [organizeError, setOrganizeError] = useState<string | null>(null);
  const searchId = useId();

  useEffect(() => {
    const id = window.setTimeout(() => {
      const next = query.trim();
      setView((current) => (current.search === next ? current : { search: next, pages: 1 }));
    }, SEARCH_DEBOUNCE_MS);
    return () => window.clearTimeout(id);
  }, [query]);

  const conversations: Conversation[] = data?.conversations ?? [];
  const agents = data?.agents ?? [];
  const selectedConversation = conversations.find((conversation) => conversation.id === selected);
  // A organização vem do daemon (pinned/archived por owner); o filtro local só
  // aplica ordenação e o botão "mostrar arquivadas"; a busca já foi feita pelo daemon.
  const prefs: ConversationPrefs = {
    pinned: conversations.filter((conversation) => conversation.pinned === true).map((conversation) => conversation.id),
    archived: conversations
      .filter((conversation) => conversation.archived === true)
      .map((conversation) => conversation.id),
  };
  const visibleConversations = organizeConversations(conversations, prefs, { query: '', showArchived });

  // Uma tentativa por abertura da tela; o que falhar continua no navegador para a próxima.
  const migrated = useRef(false);
  const runPrefs = useMemo(createPrefsQueue, []);
  useEffect(() => {
    if (data === null || migrated.current) return;
    migrated.current = true;
    migrateLocalPrefs(data.conversations, (id, patch) => client.organizeConversation(id, patch), runPrefs)
      .then((saved) => saved && refresh())
      .catch((err: unknown) => setOrganizeError(t(errorKey(err))));
  }, [client, data, refresh, runPrefs, t]);

  const organize = useCallback(
    async (conversationId: string, patch: { pinned?: boolean; archived?: boolean; read?: boolean }) => {
      setOrganizeError(null);
      try {
        // Atualiza a lista a partir da resposta do daemon sem esperar outro GET. Só os
        // campos deste pedido são aplicados: uma resposta atrasada não desfaz outra mudança.
        const updated = await runPrefs(conversationId, patch, async () => {
          const result = await client.organizeConversation(conversationId, patch);
          forgetLocalPrefs(conversationId, patch);
          return result;
        });
        const applied: Partial<Conversation> = {
          ...(patch.pinned === undefined ? {} : { pinned: updated.pinned }),
          ...(patch.archived === undefined ? {} : { archived: updated.archived }),
          ...(patch.read === undefined ? {} : { unread: updated.unread, last_read_at: updated.last_read_at }),
        };
        setData(
          (current) =>
            current && {
              ...current,
              conversations: current.conversations.map((item) =>
                item.id === conversationId ? { ...item, ...applied } : item,
              ),
            },
        );
        // Descarta uma leitura iniciada antes desta gravação, que traria o estado antigo.
        refresh();
      } catch (err) {
        setOrganizeError(t(errorKey(err)));
      }
    },
    [client, refresh, runPrefs, setData, t],
  );

  const selectConversation = useCallback(
    (conversation: Conversation) => {
      setSelected(conversation.id);
      if ((conversation.unread ?? 0) > 0) {
        void organize(conversation.id, { read: true });
      }
    },
    [organize],
  );

  useEffect(() => {
    if (selected === null && conversations[0] !== undefined) selectConversation(conversations[0]);
  }, [conversations, selectConversation, selected]);

  return (
    <section className="flex flex-col gap-md">
      <PageHeader
        title={
          selectedConversation === undefined
            ? t('navConversations')
            : `${t('navConversations')} · ${selectedConversation.title}`
        }
        meta={t('webConversationsMeta')}
        actions={
          <div className="flex flex-wrap items-center gap-xs">
            <Button variant="ghost" onClick={refresh}>
              {t('commonRefresh')}
            </Button>
            <Button
              variant="postit"
              aria-expanded={creating}
              aria-controls={createPanelId}
              onClick={() => setCreating((value) => !value)}
            >
              {creating ? t('commonClose') : t('actionNewConversation')}
            </Button>
          </div>
        }
      />
      {error !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(error))}
        </p>
      )}
      {organizeError !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {organizeError}
        </p>
      )}
      <div className="grid grid-cols-1 gap-md lg:grid-cols-[300px_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-sm">
          <Card title={t('actionNewConversation')} className="self-start w-full" id={createPanelId} hidden={!creating}>
            {creating && (
              <NewConversation
                agents={agents}
                onCreated={(id) => {
                  setSelected(id);
                  setCreating(false);
                  void refresh();
                }}
              />
            )}
          </Card>
          <Card title={t('navConversations')} className="self-start w-full">
            {loading && data === null ? (
              <p className="m-0 font-body text-[13px] text-ink-soft" aria-live="polite">
                {t('commonLoading')}
              </p>
            ) : conversations.length === 0 && view.search === '' && query.trim() === '' ? (
              <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('conversationEmptyList')}</p>
            ) : (
              <>
                <div className="flex flex-col gap-xs">
                  <label htmlFor={searchId} className="font-body text-[13px] font-semibold text-ink">
                    {t('conversationSearchLabel')}
                  </label>
                  <input
                    id={searchId}
                    type="search"
                    maxLength={200}
                    value={query}
                    onChange={(event) => setQuery(event.target.value)}
                    className="rounded-md border border-line bg-paper px-sm py-xs font-body text-[14px] text-ink"
                  />
                  <button
                    type="button"
                    aria-pressed={showArchived}
                    className="cursor-pointer self-start rounded-md border border-line bg-paper px-sm py-2xs font-body text-[13px] text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
                    onClick={() => setShowArchived((value) => !value)}
                  >
                    {t('conversationShowArchived')}
                  </button>
                </div>
                {visibleConversations.length === 0 ? (
                  <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft" aria-live="polite">
                    {t('conversationNoResults')}
                  </p>
                ) : (
                  <ul className="m-0 flex list-none flex-col gap-2xs p-0">
                    {visibleConversations.map((conversation) => {
                      const active = conversation.id === selected;
                      const pinned = prefs.pinned.includes(conversation.id);
                      const archived = prefs.archived.includes(conversation.id);
                      return (
                        <li key={conversation.id} className="flex items-stretch gap-2xs">
                          <button
                            type="button"
                            aria-current={active ? 'true' : undefined}
                            className={cn(
                              'flex min-w-0 flex-1 cursor-pointer items-center gap-xs rounded-md border px-sm py-sm text-left font-body text-[14px] leading-5 font-semibold text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus',
                              active ? 'border-leaf bg-ok-soft' : 'border-line bg-paper hover:brightness-110',
                            )}
                            onClick={() => selectConversation(conversation)}
                          >
                            <span
                              aria-hidden="true"
                              className={cn('size-2 shrink-0 rounded-[2px]', active ? 'bg-leaf' : 'bg-clay')}
                            />
                            <span className="truncate">{conversation.title}</span>
                            {pinned && <span className="sr-only">{`, ${t('conversationPinnedBadge')}`}</span>}
                            {archived && <span className="sr-only">{`, ${t('conversationArchivedBadge')}`}</span>}
                            {(conversation.unread ?? 0) > 0 && (
                              <span className="ml-auto shrink-0 rounded-xs bg-ok-soft px-xs font-mono text-[11px] leading-[15px] font-medium text-moss-text">
                                {conversation.unread}
                                <span className="sr-only"> {t('conversationUnreadBadge')}</span>
                              </span>
                            )}
                          </button>
                          <button
                            type="button"
                            aria-pressed={pinned}
                            aria-label={`${pinned ? t('conversationUnpin') : t('conversationPin')}: ${conversation.title}`}
                            className="cursor-pointer rounded-md border border-line bg-paper px-xs font-body text-[12px] text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
                            onClick={() => void organize(conversation.id, { pinned: !pinned })}
                          >
                            {pinned ? t('conversationUnpin') : t('conversationPin')}
                          </button>
                          <button
                            type="button"
                            aria-label={`${archived ? t('conversationRestore') : t('conversationArchive')}: ${conversation.title}`}
                            className="cursor-pointer rounded-md border border-line bg-paper px-xs font-body text-[12px] text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus"
                            onClick={() => void organize(conversation.id, { archived: !archived })}
                          >
                            {archived ? t('conversationRestore') : t('conversationArchive')}
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                )}
                {data?.nextCursor !== undefined && (
                  <Button
                    variant="ghost"
                    disabled={loading}
                    onClick={() => setView((c) => ({ ...c, pages: c.pages + 1 }))}
                  >
                    {t('conversationLoadMore')}
                  </Button>
                )}
              </>
            )}
          </Card>
        </div>
        <Card className="min-h-[420px]">
          {selected === null ? (
            <div className="m-auto flex max-w-sm flex-col items-center gap-2xs text-center">
              <h2 className="m-0 font-display text-[17px] font-semibold text-ink">{t('conversationEmptyTitle')}</h2>
              <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('conversationEmptyBody')}</p>
            </div>
          ) : (
            <ConversationThread key={selected} conversationId={selected} />
          )}
        </Card>
      </div>
    </section>
  );
}

function NewConversation({
  agents,
  onCreated,
}: {
  agents: { id: string; name: string }[];
  onCreated: (id: string) => void;
}) {
  const { t } = useI18n();
  const client = useMemo(() => webClient(), []);
  const [agentId, setAgentId] = useState('');
  const [title, setTitle] = useState('');
  const [pending, setPending] = useState(false);
  const [formError, setFormError] = useState<unknown>(null);

  useEffect(() => {
    if (agentId === '' && agents[0] !== undefined) setAgentId(agents[0].id);
  }, [agentId, agents]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    setFormError(null);
    setPending(true);
    try {
      const conversation = await client.createConversation(agentId, title.trim() === '' ? undefined : title.trim());
      setTitle('');
      onCreated(conversation.id);
    } catch (err) {
      setFormError(err);
    } finally {
      setPending(false);
    }
  }

  if (agents.length === 0) {
    return (
      <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">
        {t('conversationNoAgent')} {t('webConversationNoAgentHint')}
      </p>
    );
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('conversationAgent')}>
        <Select value={agentId} onChange={(event) => setAgentId(event.target.value)} required>
          {agents.map((agent) => (
            <option key={agent.id} value={agent.id}>
              {agent.name}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('conversationTitleLabel')}>
        <Input value={title} onChange={(event) => setTitle(event.target.value)} maxLength={120} />
      </Field>
      {formError !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(formError))}
        </p>
      )}
      <Button type="submit" variant="postit" disabled={pending}>
        {t('actionNewConversation')}
      </Button>
    </form>
  );
}

function ConversationThread({ conversationId }: { conversationId: string }) {
  const { t } = useI18n();
  const client = useMemo(() => webClient(), []);
  const { epoch, state } = useConnection();
  const [messages, setMessages] = useState<Message[] | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [run, setRun] = useState<Run | null>(null);
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [sendError, setSendError] = useState<unknown>(null);
  const pendingSend = useRef<{ body: string; key: string } | null>(null);
  const logRef = useRef<HTMLDivElement>(null);

  // Reload from REST on mount, on reconnect (epoch) and periodically: the hub does not
  // replay, so a missed frame is recovered here instead of duplicated.
  // biome-ignore lint/correctness/useExhaustiveDependencies: epoch is the reconnect trigger, not a value read here.
  useEffect(() => {
    let alive = true;
    client
      .listMessages(conversationId)
      .then((list) => {
        if (!alive) return;
        setMessages((current) => (current === null ? list : list.reduce(upsertMessage, current)));
        setLoadError(null);
      })
      .catch((err: unknown) => {
        if (alive) setLoadError(err);
      });
    return () => {
      alive = false;
    };
  }, [client, conversationId, epoch]);

  useEffect(() => {
    const id = window.setInterval(() => {
      client
        .listMessages(conversationId)
        .then((list) => setMessages((current) => (current === null ? list : list.reduce(upsertMessage, current))))
        .catch(() => {
          // A failed poll keeps the last good state; the banner shows the connection state.
        });
    }, 10_000);
    return () => window.clearInterval(id);
  }, [client, conversationId]);

  useEffect(() => {
    if (run === null) return;
    const status = run.status;
    if (status !== undefined && TERMINAL[status] === true) return;
    let alive = true;
    const poll = () => {
      client
        .getRun(run.id)
        .then((detail) => {
          if (alive) setRun(detail);
        })
        .catch(() => {
          // The run frame or the next poll recovers the state.
        });
    };
    const id = window.setInterval(poll, 3_000);
    poll();
    return () => {
      alive = false;
      window.clearInterval(id);
    };
  }, [client, run]);

  useStreamEvents((frame) => {
    if (isMessage(frame.data) && frame.data.conversation_id === conversationId) {
      setMessages((current) =>
        current === null ? [frame.data as Message] : upsertMessage(current, frame.data as Message),
      );
    }
    if (isRun(frame.data)) {
      setRun((current) => (current !== null && current.id === (frame.data as Run).id ? (frame.data as Run) : current));
    }
  });

  // Rolar para o fim quando chega mensagem: o efeito usa o ref, mas depende da lista.
  // biome-ignore lint/correctness/useExhaustiveDependencies: messages is the trigger for the scroll.
  useEffect(() => {
    const node = logRef.current;
    if (node !== null) node.scrollTop = node.scrollHeight;
  }, [messages]);

  async function send(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const body = draft.trim();
    if (body === '' || sending) return;
    setSendError(null);
    const key = pendingSend.current?.body === body ? pendingSend.current.key : crypto.randomUUID();
    pendingSend.current = { body, key };
    setSending(true);
    try {
      const sent = await client.sendMessage(conversationId, body, key);
      pendingSend.current = null;
      setDraft('');
      setMessages((current) => (current === null ? [sent.message] : upsertMessage(current, sent.message)));
      setRun(sent.run);
    } catch (err) {
      setSendError(err);
    } finally {
      setSending(false);
    }
  }

  async function stop() {
    if (run === null) return;
    try {
      await client.stopRun(run.id);
      setRun({ ...run, status: 'stopped' });
    } catch (err) {
      setSendError(err);
    }
  }

  async function retry() {
    if (run === null) return;
    try {
      const next = await client.retryRun(run.id, '', crypto.randomUUID());
      setRun(next);
    } catch (err) {
      setSendError(err);
    }
  }

  const status = run?.status;
  const terminal = status !== undefined && TERMINAL[status] === true;
  const failed = status === 'failed' || status === 'stopped';

  return (
    <>
      <div
        ref={logRef}
        className="flex max-h-[52vh] min-h-[220px] flex-1 flex-col gap-sm overflow-y-auto"
        role="log"
        aria-label={t('conversationMessagesLabel')}
        aria-live="polite"
      >
        {messages === null ? (
          <p className="m-0 font-mono text-[12.5px] text-ink-soft">{t('commonLoading')}</p>
        ) : messages.length === 0 ? (
          <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webConversationEmptyThread')}</p>
        ) : (
          messages.map((message) =>
            message.author_kind === 'person' ? (
              <div
                key={message.id}
                className="max-w-[85%] self-end rounded-lg bg-btn px-md py-sm font-body text-[14px] leading-[21px] whitespace-pre-wrap text-on-btn"
              >
                <span className="sr-only">{t(AUTHOR_KEY[message.author_kind])}: </span>
                {message.body}
              </div>
            ) : (
              <div
                key={message.id}
                className="flex max-w-[92%] flex-col gap-2xs self-start rounded-lg border border-line bg-paper px-md py-sm"
              >
                <span className="font-mono text-[11px] leading-[14px] font-bold tracking-[0.08em] text-moss-text uppercase">
                  {t(AUTHOR_KEY[message.author_kind])}
                  <span className="sr-only">: </span>
                </span>
                <span className="whitespace-pre-wrap font-body text-[14px] leading-[21px] text-ink">
                  {message.body}
                </span>
              </div>
            ),
          )
        )}
        {loadError !== null && (
          <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
            {t(errorKey(loadError))}
          </p>
        )}
      </div>

      {run !== null && (
        <div className="flex flex-wrap items-center gap-xs border-t border-line pt-sm">
          <output aria-live="polite">
            <Badge tone={status === undefined ? 'neutral' : RUN_TONE[status]}>
              {status === undefined ? t('commonLoading') : t(RUN_STATUS_KEY[status])}
            </Badge>
          </output>
          <span className="font-mono text-[11.5px] text-ink-soft">
            {t('usageTokensIn')} {run.tokens_in.toLocaleString()} · {t('usageTokensOut')}{' '}
            {run.tokens_out.toLocaleString()}
          </span>
          {run.error_code !== undefined && run.error_code !== '' && (
            <span className="font-body text-[12.5px] leading-[18px] text-danger-text">
              {RUN_ERROR_KEY[run.error_code] === undefined ? t('webErrorGeneric') : t(RUN_ERROR_KEY[run.error_code])}
            </span>
          )}
          {!terminal && (
            <Button variant="danger" size="sm" onClick={() => void stop()}>
              {t('actionStop')}
            </Button>
          )}
          {failed && (
            <Button variant="ghost" size="sm" onClick={() => void retry()}>
              {t('commonRetry')}
            </Button>
          )}
          {state !== 'open' && (
            <output className="font-mono text-[11px] text-warn-text">{t('webConversationReconnecting')}</output>
          )}
        </div>
      )}

      <form
        className="flex flex-col gap-xs rounded-lg border border-line bg-paper p-sm sm:flex-row sm:items-end"
        onSubmit={(event) => void send(event)}
      >
        <Textarea
          className="min-h-11 flex-1 border-transparent bg-transparent"
          aria-label={t('conversationMessageLabel')}
          disabled={sending}
          value={draft}
          placeholder={t('conversationPlaceholder')}
          onChange={(event) => {
            const next = event.target.value;
            if (pendingSend.current !== null && pendingSend.current.body !== next.trim()) pendingSend.current = null;
            setDraft(next);
          }}
          rows={2}
        />
        <Button type="submit" disabled={sending || draft.trim() === ''}>
          {sending ? t('webMessageSending') : t('actionSend')}
        </Button>
      </form>
      {sendError !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(sendError))}
        </p>
      )}
    </>
  );
}

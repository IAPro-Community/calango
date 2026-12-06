import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import type { Agent, Message, Routine, RoutineOccurrence, UsageRow } from '@calango/sdk-ts';
import {
  Badge,
  Button,
  Card,
  Field,
  Input,
  PageHeader,
  Select,
  StatCard,
  Textarea,
  cn,
  formatMicroUSD,
} from '@calango/ui';
import { webClient, type WebSession } from '../api';
import { useConnection } from '../connection';
import { errorKey } from '../errors';
import { useI18n, type MessageKey } from '../i18n';
import { useResource, type Resource } from '../useResource';

// The daily plan is one routine the browser remembers by id, so renaming it in the desktop
// does not break the Web. Without the id, the default name identifies it.
const PLAN_ROUTINE_KEY = 'calango.planRoutine';

type OccurrenceStatus = NonNullable<RoutineOccurrence['status']>;

const OCCURRENCE_KEY: Record<OccurrenceStatus, MessageKey> = {
  pending: 'webPlanStatePending',
  running: 'webPlanStateRunning',
  done: 'webPlanStateDone',
  failed: 'webPlanStateFailed',
};

const OCCURRENCE_TONE: Record<OccurrenceStatus, 'neutral' | 'warn' | 'ok' | 'danger'> = {
  pending: 'neutral',
  running: 'warn',
  done: 'ok',
  failed: 'danger',
};

function formatDateTime(iso: string, locale: string, timeZone: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  try {
    return new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'short', timeZone }).format(date);
  } catch (error) {
    // Some nodes report Go's "Local" instead of an IANA name. Keep the explicit
    // offset from the API rather than silently displaying the browser's zone.
    if (error instanceof RangeError) return iso;
    throw error;
  }
}

/** cronToTime extracts "HH:MM" from a daily cron "M H * * *". */
function cronToTime(schedule: string): string {
  const parts = schedule.split(' ');
  if (parts.length < 2) return schedule;
  const h = Number.parseInt(parts[1], 10);
  const m = Number.parseInt(parts[0], 10);
  if (Number.isNaN(h) || Number.isNaN(m)) return schedule;
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`;
}

/** timeToCron converts "HH:MM" to a daily cron "M H * * *". */
function timeToCron(time: string): string {
  const [hs, ms] = time.split(':');
  const h = Number.parseInt(hs, 10);
  const m = Number.parseInt(ms, 10);
  if (Number.isNaN(h) || Number.isNaN(m)) return time;
  return `${m} ${h} * * *`;
}

export function TodayScreen({ session }: { session: WebSession }) {
  const { t, locale } = useI18n();
  const { epoch } = useConnection();
  const client = useMemo(() => webClient(), []);

  const load = useCallback(async () => {
    const [routines, agents, usage] = await Promise.all([
      client.listRoutines(),
      client.listAgents(),
      client.getUsage({ groupBy: 'agent' }),
    ]);
    return { routines, agents, usage };
  }, [client]);
  const { data, loading, error, refresh } = useResource(load, [client, epoch], 15_000);

  const routines = data?.routines ?? [];
  const agents: Agent[] = data?.agents ?? [];
  const usage: UsageRow[] = data?.usage ?? [];

  const plan = useMemo(() => findPlan(routines, t('webPlanRoutineName')), [routines, t]);
  const planId = plan?.id;
  const loadHistory = useCallback(
    async () => ({ planId, occurrences: planId === undefined ? [] : await client.listRoutineRuns(planId) }),
    [client, planId],
  );
  const history = useResource(loadHistory, [client, planId, epoch], 20_000);
  const planHistory = {
    ...history,
    data: history.data?.planId === planId ? (history.data?.occurrences ?? null) : null,
  };

  function refreshToday() {
    refresh();
    history.refresh();
  }

  const totals = useMemo(() => {
    return usage.reduce(
      (acc, row) => ({
        tokens: acc.tokens + row.tokens_in + row.tokens_out,
        known: acc.known + row.cost_known_micros,
        estimated: acc.estimated + row.cost_estimated_micros,
        unknownRows: acc.unknownRows + row.cost_unknown_rows,
      }),
      { tokens: 0, known: 0, estimated: 0, unknownRows: 0 },
    );
  }, [usage]);

  return (
    <section className="flex flex-col gap-md">
      <PageHeader
        title={t('webNavToday')}
        meta={`${t('webPlanTimezone')}: ${session.timezone}`}
        actions={
          <Button variant="ghost" onClick={refreshToday}>
            {t('commonRefresh')}
          </Button>
        }
      />

      {error !== null && (
        <div
          className="flex flex-wrap items-center gap-sm rounded-md border border-danger bg-danger-soft px-sm py-xs"
          role="alert"
        >
          <span className="font-body text-[13px] leading-[18px] text-danger-text">{t(errorKey(error))}</span>
          <Button size="sm" variant="ghost" onClick={refreshToday}>
            {t('commonRetry')}
          </Button>
        </div>
      )}

      {loading && data === null ? (
        <p className="m-0 font-mono text-[12.5px] text-ink-soft" aria-live="polite">
          {t('commonLoading')}
        </p>
      ) : plan === null ? (
        <PlanForm client={client} agents={agents} onCreated={refresh} />
      ) : (
        <PlanCard
          key={plan.id}
          client={client}
          routine={plan}
          occurrences={planHistory.data}
          timeZone={session.timezone}
          onChanged={refreshToday}
        />
      )}

      {plan !== null && <PlanHistory history={planHistory} timeZone={session.timezone} />}
      {plan !== null && isPlanEnded(plan) && <PlanForm client={client} agents={agents} onCreated={refresh} />}

      {data !== null && error === null && (
        <div className="grid grid-cols-1 gap-sm sm:grid-cols-2 lg:grid-cols-4">
          <StatCard
            label={t('usageTokensTotal')}
            value={totals.tokens.toLocaleString(locale)}
            hint={t('webPlanCostPeriod')}
          />
          <StatCard
            label={t('usageCostKnown')}
            value={formatMicroUSD(totals.known, locale)}
            hint={t('webPlanCostPeriod')}
            hintTone="ok"
          />
          <StatCard
            label={t('usageCostEstimated')}
            value={formatMicroUSD(totals.estimated, locale)}
            hint={t('webPlanCostPeriod')}
            hintTone="warn"
          />
          <StatCard
            label={t('usageCostUnknown')}
            value={totals.unknownRows.toLocaleString(locale)}
            hint={t('usageUnknownHint')}
            hintTone={totals.unknownRows > 0 ? 'warn' : 'ok'}
          />
        </div>
      )}
    </section>
  );
}

function isPlanEnded(routine: Routine): boolean {
  return routine.ended_at != null;
}

/** Prefer an active plan; preserve a completed plan as read-only until replaced. */
function findPlan(routines: Routine[], defaultName: string): Routine | null {
  let remembered: string | null = null;
  try {
    remembered = window.localStorage.getItem(PLAN_ROUTINE_KEY);
  } catch {
    remembered = null;
  }
  const byId = remembered === null ? undefined : routines.find((routine) => routine.id === remembered);
  if (byId !== undefined && !isPlanEnded(byId)) return byId;
  const named = routines.filter((routine) => routine.name === defaultName);
  return named.find((routine) => !isPlanEnded(routine)) ?? byId ?? named[0] ?? null;
}

function PlanForm({
  client,
  agents,
  onCreated,
}: {
  client: ReturnType<typeof webClient>;
  agents: Agent[];
  onCreated: () => void;
}) {
  const { t } = useI18n();
  const [agentId, setAgentId] = useState('');
  const [time, setTime] = useState('08:00');
  const [prompt, setPrompt] = useState('');
  const [notifyOn, setNotifyOn] = useState<'always' | 'news' | 'failure'>('news');
  const [pending, setPending] = useState(false);
  const [formError, setFormError] = useState<unknown>(null);

  useEffect(() => {
    if (agentId === '' && agents[0] !== undefined) setAgentId(agents[0].id);
  }, [agentId, agents]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    setFormError(null);
    const [hours, minutes] = time.split(':').map((part) => Number.parseInt(part, 10));
    if (Number.isNaN(hours) || Number.isNaN(minutes)) {
      setFormError(new Error('invalid time'));
      return;
    }
    setPending(true);
    try {
      const routine = await client.createRoutine({
        agent_id: agentId,
        name: t('webPlanRoutineName'),
        prompt: prompt.trim() === '' ? t('webPlanPromptDefault') : prompt.trim(),
        trigger_kind: 'cron',
        // Cron of the node's time zone: the time the user picks is the local hour of the node.
        schedule: `${minutes} ${hours} * * *`,
        notify_on: notifyOn,
      });
      try {
        window.localStorage.setItem(PLAN_ROUTINE_KEY, routine.id);
      } catch {
        // Sem armazenamento, o nome padrão encontra a rotina no próximo acesso.
      }
      onCreated();
    } catch (err) {
      setFormError(err);
    } finally {
      setPending(false);
    }
  }

  if (agents.length === 0) {
    return (
      <Card title={t('webPlanRoutineName')}>
        <div className="flex flex-col gap-sm">
          <p className="m-0 font-body text-[14px] leading-5 text-ink">{t('webPlanNoAgentTitle')}</p>
          <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webPlanNoAgentBody')}</p>
        </div>
      </Card>
    );
  }

  return (
    <Card title={t('webPlanCreateTitle')}>
      <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webPlanCreateDescription')}</p>
      <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
        <Field label={t('routineAgent')}>
          <Select value={agentId} onChange={(event) => setAgentId(event.target.value)} required>
            {agents.map((agent) => (
              <option key={agent.id} value={agent.id}>
                {agent.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('webPlanTimeLabel')} hint={t('webPlanTimeHint')}>
          <Input type="time" value={time} onChange={(event) => setTime(event.target.value)} required />
        </Field>
        <Field label={t('routineNotify')}>
          <Select
            value={notifyOn}
            onChange={(event) => setNotifyOn(event.target.value as 'always' | 'news' | 'failure')}
          >
            <option value="news">{t('notifyNews')}</option>
            <option value="always">{t('notifyAlways')}</option>
            <option value="failure">{t('notifyFailure')}</option>
          </Select>
        </Field>
        <Field label={t('routinePrompt')} hint={t('webPlanPromptHint')}>
          <Textarea
            value={prompt}
            onChange={(event) => setPrompt(event.target.value)}
            rows={4}
            placeholder={t('webPlanPromptDefault')}
          />
        </Field>
        {formError !== null && (
          <p className="m-0 font-body text-[13px] leading-[18px] text-danger-text" role="alert">
            {t(errorKey(formError))}
          </p>
        )}
        <Button type="submit" variant="postit" disabled={pending}>
          {pending ? t('commonSave') : t('webPlanCreate')}
        </Button>
      </form>
    </Card>
  );
}

function PlanCard({
  client,
  routine,
  occurrences,
  timeZone,
  onChanged,
}: {
  client: ReturnType<typeof webClient>;
  routine: Routine;
  occurrences: RoutineOccurrence[] | null;
  timeZone: string;
  onChanged: () => void;
}) {
  const { t, locale } = useI18n();
  const [pending, setPending] = useState<'run' | 'pause' | null>(null);
  const [actionError, setActionError] = useState<unknown>(null);
  const [manualRunId, setManualRunId] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const ended = isPlanEnded(routine);
  const manualRunStatus = occurrences?.find((occurrence) => occurrence.id === manualRunId)?.status;
  const showManualRun = manualRunId !== null && manualRunStatus !== 'done' && manualRunStatus !== 'failed';

  async function runNow() {
    setActionError(null);
    setPending('run');
    try {
      const occurrence = await client.runRoutineNow(routine.id);
      setManualRunId(occurrence.id);
      onChanged();
    } catch (err) {
      setActionError(err);
    } finally {
      setPending(null);
    }
  }

  async function toggle() {
    setActionError(null);
    setPending('pause');
    try {
      await client.updateRoutine(routine.id, { paused: !routine.paused });
      onChanged();
    } catch (err) {
      setActionError(err);
    } finally {
      setPending(null);
    }
  }

  return (
    <Card
      title={routine.name}
      aside={
        <div className="flex flex-wrap items-center gap-2xs">
          <Badge tone={ended || routine.paused ? 'neutral' : 'ok'}>
            {t(ended ? 'routineEnded' : routine.paused ? 'routinePaused' : 'routineActive')}
          </Badge>
          <Badge tone="warn">{t('webPlanDaily')}</Badge>
        </div>
      }
    >
      {editing && !ended ? (
        <PlanEditForm
          client={client}
          routine={routine}
          onSaved={() => {
            setEditing(false);
            onChanged();
          }}
          onCancel={() => setEditing(false)}
        />
      ) : (
        <>
          <dl className="m-0 grid grid-cols-1 gap-xs sm:grid-cols-2">
            <div className="flex flex-col">
              <dt className="font-mono text-[11px] tracking-[0.08em] text-ink-soft uppercase">{t('routineNextRun')}</dt>
              <dd className="m-0 font-body text-[14px] leading-5 text-ink">
                {ended || routine.next_run_at === '' ? '—' : formatDateTime(routine.next_run_at, locale, timeZone)}
              </dd>
            </div>
            <div className="flex flex-col">
              <dt className="font-mono text-[11px] tracking-[0.08em] text-ink-soft uppercase">
                {t('routineSchedule')}
              </dt>
              <dd className="m-0 font-body text-[14px] leading-5 text-ink">{cronToTime(routine.schedule)}</dd>
            </div>
          </dl>
          {!ended && (
            <div className="flex flex-wrap items-center gap-xs">
              <Button onClick={() => void runNow()} disabled={pending !== null || routine.paused}>
                {pending === 'run' ? t('webPlanRunning') : t('webPlanRunNow')}
              </Button>
              <Button variant="ghost" onClick={() => void toggle()} disabled={pending !== null}>
                {routine.paused ? t('routineResume') : t('routinePause')}
              </Button>
              <Button variant="ghost" onClick={() => setEditing(true)} disabled={pending !== null}>
                {t('webPlanEdit')}
              </Button>
            </div>
          )}
          {!ended && showManualRun && (
            <output className="m-0 block font-body text-[12.5px] leading-[18px] text-moss-text" aria-live="polite">
              {t(manualRunStatus === 'running' ? 'webPlanRunning' : 'webPlanQueued')}
            </output>
          )}
          {actionError !== null && (
            <p className="m-0 font-body text-[13px] leading-[18px] text-danger-text" role="alert">
              {t(errorKey(actionError))}
            </p>
          )}
          {routine.conversation_id !== undefined && (
            <LastPlan client={client} conversationId={routine.conversation_id} timeZone={timeZone} />
          )}
        </>
      )}
    </Card>
  );
}

function PlanEditForm({
  client,
  routine,
  onSaved,
  onCancel,
}: {
  client: ReturnType<typeof webClient>;
  routine: Routine;
  onSaved: () => void;
  onCancel: () => void;
}) {
  const { t } = useI18n();
  const [time, setTime] = useState(() => cronToTime(routine.schedule));
  const [prompt, setPrompt] = useState(routine.prompt);
  const [notifyOn, setNotifyOn] = useState<'always' | 'news' | 'failure'>(
    (routine.notify_on as 'always' | 'news' | 'failure') ?? 'failure',
  );
  const [pending, setPending] = useState(false);
  const [formError, setFormError] = useState<unknown>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    setFormError(null);
    const schedule = timeToCron(time);
    setPending(true);
    try {
      await client.updateRoutine(routine.id, {
        schedule,
        prompt: prompt.trim() === '' ? routine.prompt : prompt.trim(),
        notify_on: notifyOn,
      });
      onSaved();
    } catch (err) {
      setFormError(err);
    } finally {
      setPending(false);
    }
  }

  return (
    <form className="flex flex-col gap-sm" onSubmit={(event) => void submit(event)}>
      <Field label={t('webPlanTimeLabel')} hint={t('webPlanTimeHint')}>
        <Input type="time" value={time} onChange={(event) => setTime(event.target.value)} required />
      </Field>
      <Field label={t('routineNotify')}>
        <Select value={notifyOn} onChange={(event) => setNotifyOn(event.target.value as 'always' | 'news' | 'failure')}>
          <option value="news">{t('notifyNews')}</option>
          <option value="always">{t('notifyAlways')}</option>
          <option value="failure">{t('notifyFailure')}</option>
        </Select>
      </Field>
      <Field label={t('routinePrompt')} hint={t('webPlanPromptHint')}>
        <Textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} rows={4} />
      </Field>
      {formError !== null && (
        <p className="m-0 font-body text-[13px] leading-[18px] text-danger-text" role="alert">
          {t(errorKey(formError))}
        </p>
      )}
      <div className="flex flex-wrap gap-xs">
        <Button type="submit" variant="postit" disabled={pending}>
          {t('webPlanSaveChanges')}
        </Button>
        <Button type="button" variant="ghost" onClick={onCancel} disabled={pending}>
          {t('webPlanCancelEdit')}
        </Button>
      </div>
    </form>
  );
}

function LastPlan({
  client,
  conversationId,
  timeZone,
}: {
  client: ReturnType<typeof webClient>;
  conversationId: string;
  timeZone: string;
}) {
  const { t, locale } = useI18n();
  const { epoch } = useConnection();
  const load = useCallback(() => client.listMessages(conversationId), [client, conversationId]);
  const { data, loading, error } = useResource(load, [client, conversationId, epoch], 20_000);
  const last = data === null ? null : lastAgentMessage(data);

  return (
    <section className="flex flex-col gap-2xs border-t border-line pt-sm">
      <h3 className="m-0 font-mono text-[11px] leading-[14px] font-bold tracking-[0.08em] text-ink-soft uppercase">
        {t('webPlanLastPlan')}
      </h3>
      {loading && last === null ? (
        <p className="m-0 font-body text-[13px] text-ink-soft" aria-live="polite">
          {t('commonLoading')}
        </p>
      ) : error !== null ? (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(error))}
        </p>
      ) : last === null ? (
        <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webPlanNoPlanYet')}</p>
      ) : (
        <article className="flex flex-col gap-2xs rounded-sm bg-paper px-sm py-xs">
          <p className="m-0 whitespace-pre-wrap font-body text-[14px] leading-[21px] text-ink">{last.body}</p>
          <p className="m-0 font-mono text-[11px] text-ink-soft">{formatDateTime(last.created_at, locale, timeZone)}</p>
        </article>
      )}
    </section>
  );
}

function lastAgentMessage(messages: Message[]): Message | null {
  for (let i = messages.length - 1; i >= 0; i -= 1) {
    if (messages[i].author_kind === 'agent') return messages[i];
  }
  return null;
}

function PlanHistory({
  history,
  timeZone,
}: {
  history: Pick<Resource<RoutineOccurrence[]>, 'data' | 'loading' | 'error'>;
  timeZone: string;
}) {
  const { t, locale } = useI18n();
  const { data, loading, error } = history;

  return (
    <Card title={t('webPlanHistory')}>
      {loading && data === null ? (
        <p className="m-0 font-body text-[13px] text-ink-soft" aria-live="polite">
          {t('commonLoading')}
        </p>
      ) : error !== null ? (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(error))}
        </p>
      ) : data === null || data.length === 0 ? (
        <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webPlanHistoryEmpty')}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-xs p-0">
          {data.map((occurrence) => {
            const status = (occurrence.status ?? 'pending') as OccurrenceStatus;
            return (
              <li
                key={occurrence.id}
                className={cn(
                  'flex flex-wrap items-center justify-between gap-xs rounded-sm border border-line bg-paper px-sm py-xs',
                )}
              >
                <span className="font-mono text-[12px] text-ink-soft">
                  {formatDateTime(occurrence.scheduled_for, locale, timeZone)}
                </span>
                <span className="flex flex-wrap items-center gap-2xs">
                  {occurrence.last_error !== undefined && occurrence.last_error !== '' && (
                    <span className="font-body text-[12px] text-danger-text">{t('webPlanFailedHint')}</span>
                  )}
                  <Badge tone={OCCURRENCE_TONE[status]}>{t(OCCURRENCE_KEY[status])}</Badge>
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

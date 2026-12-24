import { useCallback, useMemo, useState } from 'react';
import type { Approval } from '@calango/sdk-ts';
import { ApprovalCard, Button, Card, PageHeader } from '@calango/ui';
import { approvalViews, type ApprovalView, webClient } from '../api';
import { useConnection } from '../connection';
import { errorKey } from '../errors';
import { useI18n, type MessageKey } from '../i18n';
import { useResource } from '../useResource';

type ApprovalStatus = NonNullable<Approval['status']>;

const STATUS_KEY: Record<ApprovalStatus, MessageKey> = {
  pending: 'webApprovalStatusPending',
  approved: 'webApprovalStatusApproved',
  denied: 'webApprovalStatusDenied',
  expired: 'webApprovalStatusExpired',
};

const OUTCOME_KEY: Record<string, MessageKey> = {
  completed: 'webApprovalOutcomeCompleted',
  failed: 'webApprovalOutcomeFailed',
  not_run: 'webApprovalOutcomeNotRun',
};

/** sanitizedArgs shows the arguments the server sent, truncated: never a secret. */
function sanitizedArgs(args: unknown): string {
  const text = JSON.stringify(args ?? {});
  return text.length > 240 ? `${text.slice(0, 240)}…` : text;
}

/** shortDigest shows the first bytes of the digest; the full value stays in the title. */
function shortDigest(digest: string | undefined): string | null {
  if (digest === undefined || digest === '') return null;
  return digest.length > 16 ? `${digest.slice(0, 16)}…` : digest;
}

export function ApprovalsScreen() {
  const { t, locale } = useI18n();
  const { epoch } = useConnection();
  const client = useMemo(() => webClient(), []);
  const load = useCallback(async () => {
    const [pending, approved, denied, expired] = await Promise.all([
      client.listApprovals('pending'),
      client.listApprovals('approved'),
      client.listApprovals('denied'),
      client.listApprovals('expired'),
    ]);
    // The daemon returns decided_at as UTC RFC3339 (second precision); sort the merged
    // groups before the display limit, keeping records with no decision time last.
    const decided = approvalViews([...approved, ...denied, ...expired]).sort((a, b) =>
      (b.decided_at ?? '').localeCompare(a.decided_at ?? ''),
    );
    return { pending, decided };
  }, [client]);
  const { data, loading, error, refresh } = useResource(load, [client, epoch], 15_000);
  const [deciding, setDeciding] = useState<string | null>(null);
  const [actionError, setActionError] = useState<unknown>(null);
  const [receipt, setReceipt] = useState<ApprovalView | null>(null);

  async function decide(approval: ApprovalView, decision: 'approve' | 'deny') {
    setActionError(null);
    setDeciding(approval.id);
    try {
      const decided = approvalViews([await client.decideApproval(approval.id, decision, false)])[0];
      setReceipt(decided);
      refresh();
    } catch (err) {
      setActionError(err);
    } finally {
      setDeciding(null);
    }
  }

  const pending = data?.pending ?? [];
  const decided = data?.decided ?? [];

  return (
    <section className="flex flex-col gap-md">
      <PageHeader
        title={t('navApprovals')}
        meta={t('webApprovalsMeta')}
        actions={
          <Button variant="ghost" onClick={refresh}>
            {t('commonRefresh')}
          </Button>
        }
      />
      <p className="m-0 rounded-sm bg-paper px-sm py-xs font-body text-[12.5px] leading-[18px] text-ink-soft">
        {t('webApprovalsSeparateFlow')}
      </p>

      {error !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(error))}
        </p>
      )}
      {actionError !== null && (
        <p className="m-0 font-body text-[13px] text-danger-text" role="alert">
          {t(errorKey(actionError))}
        </p>
      )}
      {receipt !== null && (
        <output
          className="flex flex-wrap items-center gap-xs rounded-sm border border-leaf bg-ok-soft px-sm py-xs"
          aria-live="polite"
        >
          <span className="font-body text-[13px] leading-[18px] text-moss-text">
            {t('webApprovalReceipt')} {t(STATUS_KEY[(receipt.status ?? 'pending') as ApprovalStatus])}
            {receipt.outcome !== undefined
              ? ` · ${t(OUTCOME_KEY[receipt.outcome] ?? 'webApprovalAwaitingReceipt')}`
              : ''}
          </span>
          <Button size="sm" variant="ghost" onClick={() => setReceipt(null)}>
            {t('commonClose')}
          </Button>
        </output>
      )}

      <Card title={t('webApprovalsPendingTitle')}>
        {loading && data === null ? (
          <p className="m-0 font-body text-[13px] text-ink-soft" aria-live="polite">
            {t('commonLoading')}
          </p>
        ) : pending.length === 0 ? (
          <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('approvalEmpty')}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col gap-sm p-0">
            {approvalViews(pending).map((approval) => (
              <li key={approval.id}>
                <ApprovalCard
                  state="pending"
                  eyebrow={t('approvalPendingEyebrow')}
                  title={approval.action}
                  detail={<ApprovalDetail approval={approval} locale={locale} />}
                  actions={
                    <>
                      <Button disabled={deciding !== null} onClick={() => void decide(approval, 'approve')}>
                        {t('actionApprove')}
                      </Button>
                      <Button
                        variant="danger"
                        disabled={deciding !== null}
                        onClick={() => void decide(approval, 'deny')}
                      >
                        {t('actionDeny')}
                      </Button>
                    </>
                  }
                />
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card title={t('webApprovalsDecidedTitle')}>
        {decided.length === 0 ? (
          <p className="m-0 font-body text-[13px] leading-[19px] text-ink-soft">{t('webApprovalsDecidedEmpty')}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col gap-sm p-0">
            {decided.slice(0, 20).map((approval) => {
              const status = (approval.status ?? 'pending') as ApprovalStatus;
              return (
                <li key={approval.id}>
                  <ApprovalCard
                    state={status === 'approved' ? 'approved' : 'failed'}
                    eyebrow={t(STATUS_KEY[status])}
                    title={approval.action}
                    detail={<ApprovalDetail approval={approval} locale={locale} />}
                    receipt={
                      approval.outcome !== undefined
                        ? `${t('webApprovalReceipt')} ${t(OUTCOME_KEY[approval.outcome] ?? 'webApprovalAwaitingReceipt')}`
                        : t('webApprovalAwaitingReceipt')
                    }
                  />
                </li>
              );
            })}
          </ul>
        )}
      </Card>
    </section>
  );
}

/**
 * ApprovalDetail shows what the person decides: the action, the target, the sanitized
 * arguments, the digest of the approved snapshot and the time limit. The digest is the
 * identity of what was approved (design.md).
 */
function ApprovalDetail({ approval, locale }: { approval: ApprovalView; locale: string }) {
  const { t } = useI18n();
  const digest = shortDigest(approval.digest);
  const expires = approval.expires_at;
  const decided = approval.decided_at;
  const format = (iso: string | undefined) => {
    if (iso === undefined || iso === '') return null;
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return null;
    return new Intl.DateTimeFormat(locale, { dateStyle: 'short', timeStyle: 'short' }).format(date);
  };
  const expiresAt = format(expires);
  const decidedAt = format(decided);
  return (
    <>
      <span className="block">
        {t('approvalTarget')}: {approval.target}
      </span>
      <span className="block break-words">
        {t('webApprovalArgs')}: {sanitizedArgs(approval.args)}
      </span>
      <span className="block">{t('webApprovalArgsNote')}</span>
      {digest !== null && (
        <span className="block break-words" title={approval.digest}>
          {t('webApprovalDigest')}: <span className="font-mono">{digest}</span>
        </span>
      )}
      {expiresAt !== null && (
        <span className="block">
          {t('webApprovalExpires')}: {expiresAt}
        </span>
      )}
      {decidedAt !== null && (
        <span className="block">
          {t('webApprovalDecidedAt')}: {decidedAt}
        </span>
      )}
    </>
  );
}

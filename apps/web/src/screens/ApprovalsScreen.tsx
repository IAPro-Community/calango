import { useCallback, useMemo, useState } from 'react';
import type { Approval } from '@calango/sdk-ts';
import { ApprovalCard, Button, Card, PageHeader } from '@calango/ui';
import { webClient } from '../api';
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

/** sanitizedArgs shows the arguments the server sent, truncated: never a secret. */
function sanitizedArgs(args: unknown): string {
  const text = JSON.stringify(args ?? {});
  return text.length > 240 ? `${text.slice(0, 240)}…` : text;
}

export function ApprovalsScreen() {
  const { t } = useI18n();
  const { epoch } = useConnection();
  const client = useMemo(() => webClient(), []);
  const load = useCallback(async () => {
    const [pending, decided] = await Promise.all([client.listApprovals('pending'), client.listApprovals('approved')]);
    const denied = await client.listApprovals('denied');
    return { pending, decided: [...decided, ...denied] };
  }, [client]);
  const { data, loading, error, refresh } = useResource(load, [client, epoch], 15_000);
  const [deciding, setDeciding] = useState<string | null>(null);
  const [actionError, setActionError] = useState<unknown>(null);
  const [receipt, setReceipt] = useState<Approval | null>(null);

  async function decide(approval: Approval, decision: 'approve' | 'deny') {
    setActionError(null);
    setDeciding(approval.id);
    try {
      const decided = await client.decideApproval(approval.id, decision, false);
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
            {receipt.outcome !== undefined ? ` · ${receipt.outcome}` : ''}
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
            {pending.map((approval) => (
              <li key={approval.id}>
                <ApprovalCard
                  state="pending"
                  eyebrow={t('approvalPendingEyebrow')}
                  title={approval.action}
                  detail={
                    <>
                      <span className="block">
                        {t('approvalTarget')}: {approval.target}
                      </span>
                      <span className="block break-words">{sanitizedArgs(approval.args)}</span>
                    </>
                  }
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
                    detail={
                      <>
                        <span className="block">
                          {t('approvalTarget')}: {approval.target}
                        </span>
                        <span className="block break-words">{sanitizedArgs(approval.args)}</span>
                      </>
                    }
                    receipt={
                      approval.outcome !== undefined
                        ? `${t('webApprovalReceipt')} ${approval.outcome}`
                        : t('webApprovalNoReceipt')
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

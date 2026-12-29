import { useEffect, useId, useState } from 'react';
import { Button, Card, Input } from '@calango/ui';
import {
  RemoteOwnerPanel,
  createRemoteOwnerClient,
  REMOTE_OWNER_PATH,
  type OwnerRequest,
  type RemoteOwnerClient,
} from '@iapro/sdk-react';
import type { MessageKey } from '../../packages/i18n/generated/messages';

type Props = { t: (key: MessageKey) => string; request: OwnerRequest; desktop?: boolean };

export function ownerPath(path: string) {
  if (!path.startsWith(REMOTE_OWNER_PATH)) throw new Error('Invalid owner path');
  const name = path.slice(REMOTE_OWNER_PATH.length);
  if (!['config', 'challenge', 'authorize', 'state', 'offer', 'decision', 'cancel', 'revoke'].includes(name))
    throw new Error('Invalid owner operation');
  return `/v1/remote-connect/owner/${name}`;
}

export async function ownerResponse(response: Response) {
  if (!response.ok) throw new Error('Owner operation unavailable');
  return response.status === 204 ? undefined : response.json();
}

export function RemoteAccess({ t, request, desktop = false }: Props) {
  const inputID = useId();
  const [client, setClient] = useState<RemoteOwnerClient>();
  const [challenge, setChallenge] = useState('');
  const [answer, setAnswer] = useState('');
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const [authorized, setAuthorized] = useState(false);
  const [deadline, setDeadline] = useState(0);
  const close = () => {
    setChallenge('');
    setClient(undefined);
    setAnswer('');
    setDeadline(0);
    setFailed(false);
    setAuthorized(false);
  };
  useEffect(() => {
    if (!deadline) return;
    const timer = window.setTimeout(
      () => {
        setChallenge('');
        setClient(undefined);
        setDeadline(0);
        setFailed(true);
      },
      Math.max(0, deadline - Date.now()),
    );
    return () => window.clearTimeout(timer);
  }, [deadline]);
  async function submit() {
    setFailed(false);
    setBusy(true);
    try {
      if (!desktop && !challenge) {
        const result = (await request(`${REMOTE_OWNER_PATH}challenge`, { method: 'POST', body: '{}' })) as {
          challenge: string;
          expires_at: number;
        };
        if (!/^[A-Za-z0-9_-]{12}$/.test(result.challenge) || !Number.isFinite(result.expires_at)) throw new Error();
        setChallenge(result.challenge);
        setDeadline(result.expires_at * 1000);
      } else if (!client) {
        const { origin } = (await request(`${REMOTE_OWNER_PATH}config`, { method: 'GET' })) as { origin: string };
        setClient(createRemoteOwnerClient(request, origin));
        setChallenge('');
        setDeadline(desktop ? 0 : Date.now() + 300000);
      } else if (desktop) {
        await request(`${REMOTE_OWNER_PATH}authorize`, {
          method: 'POST',
          body: JSON.stringify({ challenge: answer.trim() }),
        });
        setAnswer('');
        setAuthorized(true);
      }
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="remote-access">
      {!client && !challenge ? (
        <Button variant="ghost" disabled={busy} onClick={() => void submit()}>
          {t('remoteOwnerTitle')}
        </Button>
      ) : (
        <Card>
          {challenge && (
            <div className="remote-challenge">
              <p>{t('remoteOwnerRequest')}</p>
              <strong>{challenge}</strong>
              <Button disabled={busy} onClick={() => void submit()}>
                {t('remoteOwnerCheck')}
              </Button>
            </div>
          )}
          {client && (
            <RemoteOwnerPanel
              client={client}
              scopes={[
                { value: 'read', label: t('scopeRead') },
                { value: 'approve_only', label: t('scopeApproveOnly') },
                { value: 'full', label: t('scopeFull') },
              ]}
              labels={{
                title: t('remoteOwnerTitle'),
                devices: t('devicesListTitle'),
                empty: t('devicesEmpty'),
                revoke: t('devicesRevoke'),
                active: t('remoteOwnerActive'),
                removed: t('remoteOwnerRemoved'),
                pairing: t('pairingTitle'),
                pair: t('remoteOwnerPair'),
                cancelPair: t('commonCancel'),
                role: t('pairingScopeLabel'),
                scope: t('pairingScopeLabel'),
                approve: t('remoteOwnerApprove'),
                reject: t('remoteOwnerReject'),
                refresh: t('commonRefresh'),
                waiting: t('remoteOwnerWaiting'),
                unavailable: t('remoteOwnerUnavailable'),
                compare: t('pairingCodeLabel'),
                localOnly: t('remoteOwnerCompare'),
                codeInput: t('remoteOwnerCode'),
                deviceLabel: t('remoteOwnerName'),
                expires: t('pairingExpiresIn'),
                offerExpired: t('pairingExpired'),
                qrLabel: t('remoteOwnerQR'),
                pendingDecision: t('remoteOwnerPending'),
                error: t('remoteOwnerError'),
                unknownDevice: t('remoteOwnerName'),
              }}
            />
          )}
          {desktop && client && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void submit();
              }}
            >
              <label htmlFor={inputID}>
                {t('remoteOwnerBrowserCode')}
                <Input
                  id={inputID}
                  required
                  autoComplete="off"
                  maxLength={12}
                  pattern={'[A-Za-z0-9_\\-]{12}'}
                  value={answer}
                  onChange={(e) => {
                    setAnswer(e.target.value);
                    setAuthorized(false);
                  }}
                />
              </label>
              <p>{t('remoteOwnerBrowserHint')}</p>
              <Button type="submit" disabled={busy || answer.length !== 12}>
                {t('remoteOwnerAuthorize')}
              </Button>
              {authorized && <output>{t('remoteOwnerAuthorized')}</output>}
            </form>
          )}
          <Button variant="ghost" disabled={busy} onClick={close}>
            {t('commonClose')}
          </Button>
        </Card>
      )}
      {failed && <p role="alert">{t('remoteOwnerError')}</p>}
    </div>
  );
}

import { useState, type FormEvent } from 'react';
import { BrandMark, Button, Card, Field, Input, PageHeader } from '@calango/ui';
import { login, LoginError, type WebSession } from '../api';
import { useI18n } from '../i18n';

/**
 * LoginScreen (#204): the browser receives a single-use pairing code from the daemon and
 * exchanges it for an HttpOnly session cookie. No token is typed here beyond that code, and
 * nothing is stored in localStorage.
 */
export function LoginScreen({ onLoggedIn }: { onLoggedIn: (session: WebSession) => void }) {
  const { t } = useI18n();
  const [code, setCode] = useState('');
  const [deviceName, setDeviceName] = useState('');
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    setError(null);
    setPending(true);
    try {
      const session = await login(
        code.trim().toUpperCase(),
        deviceName.trim() === '' ? t('webLoginDefaultDevice') : deviceName.trim(),
      );
      onLoggedIn(session);
    } catch (err) {
      if (err instanceof LoginError) {
        setError(err.code === 'rate_limited' ? t('webLoginRateLimited') : t('webLoginInvalid'));
      } else {
        setError(t('webErrorOffline'));
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-[560px] flex-col justify-center gap-lg px-md py-2xl">
      <div className="flex items-center gap-sm">
        <BrandMark className="size-10 shrink-0" />
        <div className="flex flex-col">
          <span className="font-display text-[22px] leading-7 font-bold text-ink">{t('appName')}</span>
          <span className="font-mono text-[11.5px] leading-[15px] text-ink-soft">{t('webBrandSubtitle')}</span>
        </div>
      </div>

      <Card title={t('webLoginTitle')}>
        <PageHeader title={t('webLoginHeading')} meta={t('webLoginDescription')} />
        <form className="flex flex-col gap-md" onSubmit={(event) => void submit(event)}>
          <Field label={t('webLoginCodeLabel')} hint={t('webLoginCodeHint')}>
            <Input
              value={code}
              onChange={(event) => setCode(event.target.value.toUpperCase())}
              autoComplete="one-time-code"
              autoCapitalize="characters"
              spellCheck={false}
              inputMode="text"
              maxLength={8}
              required
              aria-describedby={undefined}
            />
          </Field>
          <Field label={t('webLoginDeviceName')} hint={t('webLoginDeviceNameHint')}>
            <Input
              value={deviceName}
              onChange={(event) => setDeviceName(event.target.value)}
              autoComplete="off"
              maxLength={100}
            />
          </Field>
          {error !== null && (
            <p className="m-0 font-body text-[13px] leading-[18px] text-danger-text" role="alert">
              {error}
            </p>
          )}
          <Button type="submit" variant="postit" disabled={pending || code.trim() === ''}>
            {pending ? t('webLoginSubmitting') : t('webLoginSubmit')}
          </Button>
        </form>
      </Card>

      <Card title={t('webLoginHowToTitle')}>
        <ol className="m-0 flex list-decimal flex-col gap-xs pl-md font-body text-[13px] leading-[19px] text-ink-soft">
          <li>{t('webLoginStepDesktop')}</li>
          <li>{t('webLoginStepCode')}</li>
          <li>{t('webLoginStepExpire')}</li>
        </ol>
      </Card>

      <section aria-label={t('webLoginSecurityTitle')} className="flex flex-col gap-2xs">
        <h2 className="m-0 font-mono text-[11px] leading-[14px] font-bold tracking-[0.08em] text-ink-soft uppercase">
          {t('webLoginSecurityTitle')}
        </h2>
        <ul className="m-0 flex list-disc flex-col gap-2xs pl-md font-body text-[12.5px] leading-[18px] text-ink-soft">
          <li>{t('webLoginSecurityCookie')}</li>
          <li>{t('webLoginSecurityToken')}</li>
          <li>{t('webLoginSecurityRevoke')}</li>
          <li>{t('webLoginSecuritySameOrigin')}</li>
        </ul>
      </section>
    </main>
  );
}

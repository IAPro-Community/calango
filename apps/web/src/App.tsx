import { RemoteAccess } from '../../shared/RemoteAccess';
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import {
  BrandMark,
  Button,
  Card,
  NavItem,
  NodePill,
  setThemePreference,
  type ThemePreference,
  useThemePreference,
} from '@calango/ui';
import { ownerRequest, loadSession, logout, setUnauthorizedHandler, webClient, type WebSession } from './api';
import { ConnectionProvider, useConnection } from './connection';
import { errorKey } from './errors';
import { LocaleProvider, useI18n } from './i18n';
import { useResource } from './useResource';
import { ApprovalsScreen } from './screens/ApprovalsScreen';
import { ConversationsScreen } from './screens/ConversationsScreen';
import { LoginScreen } from './screens/LoginScreen';
import { TodayScreen } from './screens/TodayScreen';

type Section = 'today' | 'conversations' | 'approvals';

const SECTIONS: Section[] = ['today', 'conversations', 'approvals'];

function readSection(): Section {
  const raw = window.location.hash.replace(/^#\/?/, '');
  return (SECTIONS as string[]).includes(raw) ? (raw as Section) : 'today';
}

type BootState = 'loading' | 'anonymous' | 'authenticated' | 'error';

export function App() {
  // O LocaleProvider mora dentro do App: o entrypoint (main.tsx) monta só o <App/>, e
  // qualquer consumidor do componente (o app real, um teste, uma tela isolada) recebe o
  // contexto de idioma sem depender de um embrulho externo. Sem isto, useI18n quebra em
  // tempo de execução e a página fica em branco.
  return (
    <LocaleProvider>
      <ConnectionProvider>
        <Shell />
        <LegalFooter />
      </ConnectionProvider>
    </LocaleProvider>
  );
}

function LegalFooter() {
  const { t } = useI18n();
  return (
    <footer className="px-md py-sm font-body text-sm text-ink-soft">
      <a className="underline" href="/web/legal/notices.html">
        {t('webLegalNotices')}
      </a>
    </footer>
  );
}

function Shell() {
  const { t } = useI18n();
  const [boot, setBoot] = useState<BootState>('loading');
  const [session, setSession] = useState<WebSession | null>(null);
  const [expired, setExpired] = useState(false);

  const boot_session = useCallback(async () => {
    setBoot('loading');
    try {
      const found = await loadSession();
      setSession(found);
      setExpired(false);
      setBoot(found === null ? 'anonymous' : 'authenticated');
    } catch {
      setBoot('error');
    }
  }, []);

  useEffect(() => {
    void boot_session();
  }, [boot_session]);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      setSession(null);
      setExpired(true);
      setBoot('anonymous');
    });
    return () => setUnauthorizedHandler(null);
  }, []);

  if (boot === 'loading') {
    return (
      <main className="flex min-h-dvh items-center justify-center px-md" aria-live="polite">
        <p className="m-0 font-mono text-[12.5px] text-ink-soft">{t('commonLoading')}</p>
      </main>
    );
  }

  if (boot === 'error') {
    return (
      <main className="mx-auto flex min-h-dvh w-full max-w-[480px] flex-col justify-center gap-md px-md">
        <p className="m-0 font-body text-[14px] leading-5 text-danger-text" role="alert">
          {t('webBootError')}
        </p>
        <Button onClick={() => void boot_session()}>{t('commonRetry')}</Button>
      </main>
    );
  }

  if (boot === 'anonymous' || session === null) {
    return (
      <>
        {expired && (
          <output className="m-0 block border-b border-line bg-warn-soft px-md py-sm text-center font-body text-[13px] leading-[18px] text-warn-text">
            {t('webSessionExpired')}
          </output>
        )}
        <LoginScreen
          onLoggedIn={(next) => {
            setSession(next);
            setExpired(false);
            setBoot('authenticated');
          }}
        />
      </>
    );
  }

  return <Authenticated session={session} onLogout={() => setBoot('anonymous')} />;
}

function Authenticated({ session, onLogout }: { session: WebSession; onLogout: () => void }) {
  const { t, locale, locales, setLocale } = useI18n();
  const { state, epoch } = useConnection();
  const theme = useThemePreference();
  const [section, setSection] = useState<Section>(readSection);
  const mainRef = useRef<HTMLElement>(null);
  // O id do alvo do "pular para o conteúdo" é único na página, mesmo com mais de um shell.
  const mainId = useId();
  const client = useMemo(() => webClient(), []);

  const loadPending = useCallback(async () => (await client.listApprovals('pending')).length, [client]);
  const {
    data: pending,
    error: pendingError,
    refresh: refreshPending,
  } = useResource(loadPending, [client, epoch, section], 10_000);

  useEffect(() => {
    const onHash = () => setSection(readSection());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  function open(next: Section) {
    setSection(next);
    window.location.hash = `#/${next}`;
    window.requestAnimationFrame(() => mainRef.current?.focus());
  }

  const nodeState =
    state === 'open' ? 'online' : state === 'connecting' ? 'working' : state === 'reconnecting' ? 'working' : 'offline';
  const nodeLabel =
    state === 'open'
      ? t('webConnectionOnline')
      : state === 'closed'
        ? t('webConnectionOffline')
        : t('webConnectionReconnecting');

  return (
    <div className="flex min-h-dvh flex-col bg-bg text-ink">
      <a
        href={`#${mainId}`}
        className="sr-only rounded-sm bg-card px-sm py-xs font-body text-[13px] text-ink focus:not-sr-only focus:absolute focus:top-xs focus:left-xs focus:z-20"
      >
        {t('webSkipToContent')}
      </a>
      <header className="sticky top-0 z-10 flex flex-wrap items-center justify-between gap-sm border-b border-line bg-card px-md py-sm">
        <div className="flex min-w-0 items-center gap-xs">
          <BrandMark />
          <div className="flex min-w-0 flex-col">
            <span className="truncate font-display text-[18px] leading-6 font-bold text-ink">{t('appName')}</span>
            <span className="truncate font-mono text-[11px] leading-[14px] text-ink-soft">
              {t('webSignedInAs')} {session.device_name}
            </span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-xs">
          <NodePill
            kind="pc"
            state={nodeState}
            label={t('webNodeLabel')}
            status={nodeLabel}
            className="h-9 lg:hidden"
          />
          <ThemeSwitch value={theme} onChange={setThemePreference} />
          <label className="flex items-center gap-2xs font-mono text-[11px] text-ink-soft">
            <span className="sr-only">{t('webLanguage')}</span>
            <select
              className="min-h-9 cursor-pointer rounded-sm border border-clay bg-paper px-xs font-body text-[12.5px] text-ink"
              value={locale}
              onChange={(event) => setLocale(event.target.value as (typeof locales)[number])}
              aria-label={t('webLanguage')}
            >
              {locales.map((item) => (
                <option key={item} value={item}>
                  {item}
                </option>
              ))}
            </select>
          </label>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              void logout().finally(onLogout);
            }}
          >
            {t('webLogout')}
          </Button>
        </div>
      </header>

      <div className="mx-auto flex w-full max-w-[1440px] flex-1 flex-col gap-md px-md py-md lg:flex-row lg:gap-lg lg:px-lg">
        <aside className="flex w-full shrink-0 flex-col gap-sm lg:w-[208px]">
          <nav aria-label={t('webNavLabel')}>
            <ul className="m-0 flex flex-wrap list-none gap-2xs overflow-visible p-0 lg:flex-col">
              <li>
                <NavItem
                  className="w-auto shrink-0 lg:w-full"
                  active={section === 'today'}
                  onClick={() => open('today')}
                >
                  {t('webNavToday')}
                </NavItem>
              </li>
              <li>
                <NavItem
                  className="w-auto shrink-0 lg:w-full"
                  active={section === 'conversations'}
                  onClick={() => open('conversations')}
                >
                  {t('navConversations')}
                </NavItem>
              </li>
              <li>
                <NavItem
                  className="w-auto shrink-0 lg:w-full"
                  active={section === 'approvals'}
                  count={pendingError === null ? (pending ?? 0) : 0}
                  countLabel={`${pendingError === null ? (pending ?? 0) : 0} ${t('navPending')}`}
                  onClick={() => open('approvals')}
                >
                  {t('navApprovals')}
                </NavItem>
              </li>
            </ul>
          </nav>
          <div className="hidden border-t border-line pt-sm lg:block">
            <NodePill kind="pc" state={nodeState} label={t('webNodeLabel')} status={nodeLabel} />
          </div>
        </aside>

        <div className="flex min-w-0 flex-1 flex-col gap-md">
          {state !== 'open' && (
            <output
              className="m-0 block rounded-sm border border-tangerine bg-warn-soft px-sm py-xs font-body text-[12.5px] leading-[18px] text-warn-text"
              aria-live="polite"
            >
              {state === 'closed' ? t('webConnectionOfflineHint') : t('webConnectionReconnectingHint')}
            </output>
          )}

          <main id={mainId} ref={mainRef} tabIndex={-1} className="min-w-0 flex-1 focus:outline-none">
            {session.local_owner_available && <RemoteAccess request={ownerRequest} t={t} />}
            {section === 'today' && (
              <div className="flex flex-col gap-md">
                <Card title={t('webApprovalsPendingTitle')}>
                  <div className="flex flex-wrap items-center justify-between gap-sm">
                    <p className="m-0 font-body text-[14px] text-ink" aria-live="polite">
                      {pendingError !== null
                        ? t(errorKey(pendingError))
                        : pending === null
                          ? t('commonLoading')
                          : pending === 0
                            ? t('approvalEmpty')
                            : `${pending.toLocaleString(locale)} ${t('navPending')}`}
                    </p>
                    {pendingError !== null ? (
                      <Button variant="ghost" onClick={refreshPending}>
                        {t('commonRetry')}
                      </Button>
                    ) : pending !== null && pending > 0 ? (
                      <Button onClick={() => open('approvals')}>{t('navApprovals')}</Button>
                    ) : null}
                  </div>
                </Card>
                <TodayScreen session={session} />
              </div>
            )}
            {section === 'conversations' && <ConversationsScreen />}
            {section === 'approvals' && <ApprovalsScreen />}
          </main>
        </div>
      </div>
    </div>
  );
}

function ThemeSwitch({ value, onChange }: { value: ThemePreference; onChange: (next: ThemePreference) => void }) {
  const { t } = useI18n();
  const options: { value: ThemePreference; label: string }[] = [
    { value: 'dark', label: t('settingsThemeDark') },
    { value: 'light', label: t('settingsThemeLight') },
    { value: 'system', label: t('settingsThemeSystem') },
  ];
  return (
    <fieldset className="m-0 flex items-center gap-2xs border-0 p-0">
      <legend className="sr-only">{t('settingsTheme')}</legend>
      {options.map((option) => (
        <Button
          key={option.value}
          variant={value === option.value ? 'primary' : 'ghost'}
          size="sm"
          aria-pressed={value === option.value}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </Button>
      ))}
    </fieldset>
  );
}

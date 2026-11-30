import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { messages, type Locale, type MessageKey } from '../../../packages/i18n/generated/messages';

export type { Locale, MessageKey };
export type Translate = (key: MessageKey) => string;

const LOCALE_KEY = 'calango.locale';
const LOCALES: Locale[] = ['pt-BR', 'en', 'es'];

/** detectLocale follows the browser, falling back to pt-BR like the desktop. */
export function detectLocale(): Locale {
  const lang = (navigator.language || '').toLowerCase();
  if (lang.startsWith('en')) return 'en';
  if (lang.startsWith('es')) return 'es';
  return 'pt-BR';
}

function readLocale(): Locale {
  try {
    const saved = window.localStorage.getItem(LOCALE_KEY);
    if (saved !== null && (LOCALES as string[]).includes(saved)) {
      return saved as Locale;
    }
  } catch {
    // Sem armazenamento, a escolha vale só nesta página.
  }
  return detectLocale();
}

export function translator(locale: Locale): Translate {
  return (key) => messages[locale][key];
}

interface I18nValue {
  locale: Locale;
  locales: Locale[];
  setLocale: (next: Locale) => void;
  t: Translate;
}

const I18nContext = createContext<I18nValue | null>(null);

/** LocaleProvider keeps the chosen language in localStorage and names the document. */
export function LocaleProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(readLocale);
  const t = useMemo(() => translator(locale), [locale]);
  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next);
    try {
      window.localStorage.setItem(LOCALE_KEY, next);
    } catch {
      // Sem armazenamento, a escolha vale só nesta página.
    }
  }, []);

  const value = useMemo<I18nValue>(() => ({ locale, locales: LOCALES, setLocale, t }), [locale, setLocale, t]);
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n(): I18nValue {
  const value = useContext(I18nContext);
  if (value === null) {
    throw new Error('useI18n must be used inside LocaleProvider');
  }
  return value;
}

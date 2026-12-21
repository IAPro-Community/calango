import { useSyncExternalStore } from 'react';
import { messages, type Locale, type MessageKey } from '../../../../packages/i18n/generated/messages';

export type { Locale, MessageKey };
export type Translate = (key: MessageKey) => string;

// A preferência de idioma fica no renderer do desktop, espelhando theme.ts: "system"
// segue o idioma do sistema operacional e qualquer outro valor fixa a escolha com a
// chave calango.locale no localStorage.
export type LanguagePreference = Locale | 'system';

const STORAGE_KEY = 'calango.locale';
const LOCALES: readonly Locale[] = ['pt-BR', 'en', 'es'];
const listeners = new Set<() => void>();
let preference: LanguagePreference = readStored();

function systemLocale(): Locale {
  const lang = (navigator.language || '').toLowerCase();
  if (lang.startsWith('en')) return 'en';
  if (lang.startsWith('es')) return 'es';
  return 'pt-BR';
}

function readStored(): LanguagePreference {
  try {
    const value = window.localStorage.getItem(STORAGE_KEY);
    if (value === 'system' || (LOCALES as readonly string[]).includes(value ?? '')) {
      return value as LanguagePreference;
    }
  } catch {
    // Sem armazenamento, vale o idioma do sistema nesta sessão.
  }
  return 'system';
}

export function resolveLocale(value: LanguagePreference): Locale {
  return value === 'system' ? systemLocale() : value;
}

export function detectLocale(): Locale {
  return resolveLocale(preference);
}

export function setLanguagePreference(next: LanguagePreference): void {
  preference = next;
  try {
    window.localStorage.setItem(STORAGE_KEY, next);
  } catch {
    // Sem armazenamento, a escolha vale só nesta sessão.
  }
  const resolved = resolveLocale(next);
  document.documentElement.lang = resolved;
  for (const listener of listeners) listener();
}

/** initLanguage aplica o idioma salvo antes do primeiro render. */
export function initLanguage(): void {
  document.documentElement.lang = resolveLocale(preference);
  window.addEventListener?.('languagechange', () => {
    if (preference === 'system') {
      document.documentElement.lang = systemLocale();
      for (const listener of listeners) listener();
    }
  });
}

export function translator(locale: Locale): Translate {
  return (key) => messages[locale][key];
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useLanguagePreference(): LanguagePreference {
  return useSyncExternalStore(subscribe, () => preference);
}

/** useTranslate devolve a função de tradução reativa à preferência de idioma. */
export function useTranslate(): { locale: Locale; t: Translate } {
  const current = useLanguagePreference();
  const locale = resolveLocale(current);
  return { locale, t: translator(locale) };
}

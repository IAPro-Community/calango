// Compatibilidade: os tipos e o tradutor vivem em language.ts (preferência persistida).
export {
  detectLocale,
  initLanguage,
  resolveLocale,
  setLanguagePreference,
  translator,
  useLanguagePreference,
  useTranslate,
  type LanguagePreference,
  type Locale,
  type MessageKey,
  type Translate,
} from './language';

// Preferência de idioma do desktop: o sistema decide "system", a escolha manual persiste
// em localStorage e o documento acompanha o locale resolvido.
import { beforeEach, describe, expect, it } from 'vitest';
import { detectLocale, initLanguage, resolveLocale, setLanguagePreference, translator } from './language';

const systemLocale = ['en-US', 'es-ES', 'pt-BR'].includes(navigator.language)
  ? navigator.language.startsWith('en')
    ? 'en'
    : navigator.language.startsWith('es')
      ? 'es'
      : 'pt-BR'
  : 'pt-BR';
const otherLocale = systemLocale === 'en' ? 'pt-BR' : 'en';

beforeEach(() => {
  window.localStorage.clear();
  document.documentElement.lang = '';
  setLanguagePreference('system');
});

describe('preferência de idioma', () => {
  it('segue o idioma do sistema por padrão', () => {
    expect(resolveLocale('system')).toBe(systemLocale);
    expect(detectLocale()).toBe(systemLocale);
  });

  it('fixa a escolha manual e atualiza html lang', () => {
    setLanguagePreference(otherLocale);
    expect(detectLocale()).toBe(otherLocale);
    expect(document.documentElement.lang).toBe(otherLocale);
    expect(window.localStorage.getItem('calango.locale')).toBe(otherLocale);
    expect(translator(otherLocale)('settingsLanguage')).toBe(otherLocale === 'en' ? 'Language' : 'Idioma');

    setLanguagePreference(systemLocale);
    expect(document.documentElement.lang).toBe(systemLocale);
    expect(window.localStorage.getItem('calango.locale')).toBe(systemLocale);
  });

  it('initLanguage aplica o idioma salvo antes do primeiro render', () => {
    setLanguagePreference(otherLocale);
    document.documentElement.lang = '';
    initLanguage();
    expect(document.documentElement.lang).toBe(otherLocale);
  });

  it('ignora valor storage desconhecido e volta ao sistema', () => {
    window.localStorage.setItem('calango.locale', 'fr');
    setLanguagePreference('system');
    expect(resolveLocale('system')).toBe(systemLocale);
  });
});

// A preferência de tema é compartilhada com o Web (packages/ui/src/theme.ts); o desktop
// mantém este módulo para os imports existentes e para os testes do renderer.
export {
  initTheme,
  resolveTheme,
  setThemePreference,
  type Theme,
  type ThemePreference,
  useThemePreference,
} from '@calango/ui';

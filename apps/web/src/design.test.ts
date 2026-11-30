/// <reference types="node" />
// Guardas de Design System (#175/#204): nenhuma cor arbitrária nas telas, nenhuma string de
// UI fora do catálogo i18n, e o tema/tokens oficiais vindo do pacote compartilhado.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { describe, expect, it } from 'vitest';
import { messages, type MessageKey } from '../../../packages/i18n/generated/messages';

const root = path.resolve(__dirname);
const HEX = /#[0-9a-fA-F]{3,8}\b/g;
const COLOR_FN = /\b(?:rgba?|hsla?)\s*\(/;

/** stripComments removes line and block comments, where issue numbers like #204 are not colors. */
function stripComments(text: string): string {
  return text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:])\/\/.*$/gm, '$1');
}

function sources(dir: string, out: string[] = []): string[] {
  for (const entry of readdirSync(dir)) {
    const full = path.join(dir, entry);
    if (statSync(full).isDirectory()) {
      if (entry === 'test' || entry === 'node_modules') continue;
      sources(full, out);
      continue;
    }
    if (!/\.(ts|tsx)$/.test(entry)) continue;
    if (/\.test\.(ts|tsx)$/.test(entry)) continue;
    out.push(full);
  }
  return out;
}

const files = sources(root);

describe('Design System do Web', () => {
  const repositoryRoot = path.resolve(root, '../../..');

  it('não usa cor hardcoded nas telas', () => {
    const offenders: string[] = [];
    for (const file of files) {
      const text = stripComments(readFileSync(file, 'utf8'));
      const hex = text.match(HEX);
      if (hex !== null) offenders.push(`${path.relative(root, file)}: ${hex.join(', ')}`);
      if (COLOR_FN.test(text)) offenders.push(`${path.relative(root, file)}: função de cor`);
    }
    expect(offenders).toEqual([]);
  });

  it('usa os tokens semânticos do tema compartilhado', () => {
    const css = stripComments(readFileSync(path.join(root, 'styles.css'), 'utf8'));
    expect(css).toContain('@import "@calango/ui/styles/theme.css"');
    expect(css).not.toContain('packages/tokens/generated/tokens.css');
    const sharedTheme = stripComments(
      readFileSync(path.join(repositoryRoot, 'packages/ui/src/styles/theme.css'), 'utf8'),
    );
    expect(sharedTheme).toContain('@import "../../../tokens/generated/tokens.css"');
    expect(css).not.toMatch(HEX);
    // Toda cor da base vem de --cl-* / --calango-*.
    for (const [, value] of css.matchAll(/(?:background|color|border-color):\s*([^;]+);/g)) {
      expect(value.trim().startsWith('var(--cl-') || value.trim().startsWith('var(--calango-')).toBe(true);
    }
  });

  it('mantém todo texto de UI no catálogo i18n', () => {
    const catalog = new Set(Object.keys(messages['pt-BR']));
    const missing: string[] = [];
    for (const file of files) {
      const text = readFileSync(file, 'utf8');
      for (const [, key] of text.matchAll(/\bt\('([A-Za-z0-9]+)'\)/g)) {
        if (!catalog.has(key)) missing.push(`${path.relative(root, file)}: ${key}`);
      }
    }
    expect(missing).toEqual([]);
  });

  it('tem as três línguas com o mesmo conjunto de chaves', () => {
    const reference = Object.keys(messages['pt-BR']).sort();
    expect(Object.keys(messages.en).sort()).toEqual(reference);
    expect(Object.keys(messages.es).sort()).toEqual(reference);
  });

  it('não importa componente do desktop nem Electron', () => {
    for (const file of files) {
      const text = readFileSync(file, 'utf8');
      expect(text).not.toContain('apps/desktop');
      expect(text).not.toContain("from 'electron'");
    }
  });

  it('não embute assets como data: URI (o CSP do daemon bloqueia data: em font-src)', () => {
    // O daemon serve o cliente com font-src 'self'. Uma fonte embutida no CSS como
    // data: URI é bloqueada pelo navegador e o texto cai na fonte do sistema. O build
    // precisa manter assetsInlineLimit em 0 para que tudo vire arquivo em /web/assets/.
    const config = readFileSync(path.join(root, '..', 'vite.config.ts'), 'utf8');
    expect(config).toContain('assetsInlineLimit: 0');
  });

  it('declara as chaves usadas como MessageKey', () => {
    // Um typo em t('...') quebra o typecheck; este teste garante que as chaves usadas nos
    // testes também existem no catálogo.
    const used: MessageKey[] = ['webNavToday', 'webPlanRoutineName', 'webApprovalReceipt'];
    for (const key of used) expect(messages['pt-BR'][key]).toBeTruthy();
  });
});

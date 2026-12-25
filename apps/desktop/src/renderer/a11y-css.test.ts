/// <reference types="node" />
// Regras de acessibilidade do CSS do desktop: sem redução de movimento, a transição do
// botão continua; e o foco precisa de um contorno visível nos dois temas.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const css = readFileSync(join(__dirname, 'styles.css'), 'utf8');

describe('estilos de acessibilidade do desktop', () => {
  it('desliga animação e transição quando o sistema pede menos movimento', () => {
    expect(css).toMatch(/@media\s*\(prefers-reduced-motion:\s*reduce\)/);
    expect(css).toMatch(/transition-duration:\s*0\.01ms\s*!important/);
    expect(css).toMatch(/animation-duration:\s*0\.01ms\s*!important/);
  });

  it('mantém o contorno de foco nos dois temas', () => {
    expect(css).toMatch(/:focus-visible\s*\{[^}]*outline:\s*3px\s+solid/);
    expect(css).toMatch(/\[data-theme="light"\]\s+:focus-visible/);
  });
});


## 21/12/2026 — idioma e a11y do desktop (PRs #338 e #339)

- **#338 `feat/desktop-language`** (e2be0b5, a partir de develop 3f91410): seletor de idioma em Configurações → Aparência (Seguir o sistema / pt-BR / en / es), persistido em `localStorage`, aplicado antes da primeira pintura; `document.lang` acompanha. O host em `LANG=en_US.UTF-8` mostrava tudo em inglês. 85/85 renderer, e2e a11y 4/4, desktop 12/12, contracts ok.
- **#339 `feat/desktop-a11y-motion-skip`** (612ad87): `prefers-reduced-motion` no desktop (não existia), skip link "Ir para o conteúdo" (o `.sr-only` legado duplicava a utilidade e seu `clip: rect()` deixava a caixa focada sem hit-test — removido), `aria-busy` nas 8 telas de lista durante o primeiro carregamento.
- Pacote com o seletor: `.overnight/entrega/7fa7ab8-chave-embutida-com-idioma/` (deb `89dc8b99…`, AppImage `5eb65cc9…`).
- Pendente (não é código): Orca/leitor de tela real, revisão visual/Figma (#175), piloto #188 (5 pessoas × 7 dias).

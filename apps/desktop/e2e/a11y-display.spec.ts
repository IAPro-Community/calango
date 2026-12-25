// Alto contraste (forced-colors) e zoom de 200% nas 11 telas do Electron (issue #48).
//
// Limites: o alto contraste é emulado pelo Chromium em Linux (`forcedColors: 'active'`) e o zoom vem de
// `webContents.setZoomFactor(2)`. Isso não substitui o modo de alto contraste do Windows, o Narrador, o NVDA
// nem uma pessoa usando o app: esses critérios seguem pendentes em DEV/AUDITORIA_ACESSIBILIDADE.md.
import { writeFileSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { expect, onboard, t, test, type Desktop } from './app';

const screens = [
  ['conversations', 'navConversations'],
  ['approvals', 'navApprovals'],
  ['routines', 'navRoutines'],
  ['tasks', 'navTasks'],
  ['agents', 'navAgents'],
  ['skills', 'navSkills'],
  ['usage', 'navUsage'],
  ['audit', 'navAudit'],
  ['settings', 'navSettings'],
  ['terminal', 'navTerminal'],
  ['browser', 'navBrowser'],
  ['devices', 'navDevices'],
] as const;

type NavKey = (typeof screens)[number][1];

const MAX_TAB_STOPS = 80;
const FOCUSABLE = 'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])';

async function openScreen(page: Page, key: NavKey): Promise<void> {
  await page.getByRole('button', { name: t(key), exact: true }).click();
  await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
  // Algumas telas carregam dados depois do título (ex.: Maestro em Configurações): espera a lista de controles parar.
  let last = -1;
  for (let i = 0; i < 20; i++) {
    const count = await page.evaluate((selector) => document.querySelectorAll(selector).length, FOCUSABLE);
    if (count === last) return;
    last = count;
    await page.waitForTimeout(250);
  }
}

/** setWindow fixes the window at 1440 x 900 and applies the zoom factor; it returns what Electron reports. */
async function setWindow(app: Desktop['app'], zoom: number): Promise<{ zoom: number; content: number[] }> {
  return app.evaluate(({ BrowserWindow }, factor) => {
    const win = BrowserWindow.getAllWindows()[0];
    win.setBounds({ x: 0, y: 0, width: 1440, height: 900 });
    win.webContents.setZoomFactor(factor);
    return { zoom: win.webContents.getZoomFactor(), content: win.getContentSize() };
  }, zoom);
}

/** capture saves what the window really shows (`page.screenshot` clips a zoomed Electron page). */
async function capture(app: Desktop['app'], file: string): Promise<void> {
  const base64 = await app.evaluate(async ({ BrowserWindow }) => {
    const image = await BrowserWindow.getAllWindows()[0].webContents.capturePage();
    return image.toPNG().toString('base64');
  });
  writeFileSync(file, Buffer.from(base64, 'base64'));
}

interface Stop {
  tag: string;
  name: string;
  outlineStyle: string;
  outlineWidth: number;
  outlineColor: string;
  canvas: string;
  visible: boolean;
  covered: boolean;
  /** Campos de data têm o foco desenhado pelo Chromium no subcampo, não no `input`. */
  nativeFocus: boolean;
}

/**
 * tabThrough presses Tab from the first menu item until focus comes back to it (a full lap) or leaves the page, and
 * describes each stop as drawn: outline, and whether the box is on screen and not covered by another element.
 */
async function tabThrough(page: Page): Promise<{ stops: Stop[]; complete: boolean }> {
  await page.evaluate(() => {
    for (const el of document.querySelectorAll('[data-e2e-reached], [data-e2e-first]')) {
      el.removeAttribute('data-e2e-reached');
      el.removeAttribute('data-e2e-first');
    }
  });
  await page.getByRole('button', { name: t(screens[0][1]), exact: true }).focus();
  // Um foco dado por script não conta como foco de teclado; Tab e Shift+Tab ligam o :focus-visible.
  await page.keyboard.press('Tab');
  await page.keyboard.press('Shift+Tab');
  await page.evaluate(() => document.activeElement?.setAttribute('data-e2e-first', ''));
  const stops: Stop[] = [];
  let complete = false;
  for (let i = 0; i < MAX_TAB_STOPS; i++) {
    const stop = await page.evaluate((): Stop | null => {
      const el = document.activeElement as HTMLElement | null;
      if (!el || el === document.body) return null;
      // Voltou ao primeiro controle: uma volta completa.
      if (el.hasAttribute('data-e2e-reached') && el.hasAttribute('data-e2e-first')) return null;
      el.setAttribute('data-e2e-reached', '');
      const style = getComputedStyle(el);
      const rect = el.getBoundingClientRect();
      const viewport = document.documentElement;
      // Caixas mais altas que a janela (campo de texto grande) só precisam ter uma parte na tela.
      const visible =
        rect.width > 0 &&
        rect.height > 0 &&
        rect.left >= -0.5 &&
        rect.right <= viewport.clientWidth + 0.5 &&
        rect.bottom > 0 &&
        rect.top < viewport.clientHeight;
      const probe = document.elementFromPoint(
        rect.left + rect.width / 2,
        Math.min(Math.max(rect.top + rect.height / 2, 1), viewport.clientHeight - 1),
      );
      return {
        tag: el.tagName.toLowerCase(),
        name:
          el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 40) ?? el.getAttribute('type') ?? el.tagName,
        outlineStyle: style.outlineStyle,
        outlineWidth: Number.parseFloat(style.outlineWidth),
        outlineColor: style.outlineColor,
        canvas: getComputedStyle(document.body).backgroundColor,
        visible,
        covered: !probe || !(probe === el || el.contains(probe) || probe.contains(el)),
        nativeFocus:
          el instanceof HTMLInputElement && ['date', 'datetime-local', 'time', 'month', 'week'].includes(el.type),
      };
    });
    if (!stop) {
      complete = true;
      break;
    }
    stops.push(stop);
    await page.keyboard.press('Tab');
  }
  return { stops, complete };
}

function outlineProblems(slug: string, { stops, complete }: { stops: Stop[]; complete: boolean }): string[] {
  const problems: string[] = [];
  if (!complete)
    problems.push(`${slug}: Tab não completou a volta em ${MAX_TAB_STOPS} controles; o resto não foi conferido`);
  if (stops.length < 2) problems.push(`${slug}: Tab percorreu só ${stops.length} controle(s)`);
  for (const stop of stops) {
    const label = `${slug}: ${stop.tag} "${stop.name}"`;
    if (!stop.nativeFocus && (stop.outlineStyle === 'none' || stop.outlineWidth < 2)) {
      problems.push(`${label} sem contorno de foco (${stop.outlineStyle} ${stop.outlineWidth}px)`);
    }
    if (!stop.nativeFocus && stop.outlineColor === stop.canvas) {
      problems.push(`${label} contorno com a cor do fundo (${stop.canvas})`);
    }
  }
  return problems;
}

/** forcedColorsProblems audits the open screen with `forced-colors: active`. */
async function forcedColorsProblems(page: Page, slug: string): Promise<{ problems: string[]; menu: unknown }> {
  const menu = await page.evaluate(() => {
    const describe = (el: Element) => {
      const s = getComputedStyle(el);
      return {
        fontWeight: s.fontWeight,
        border: `${s.borderTopWidth} ${s.borderTopStyle}`,
        textDecoration: s.textDecorationLine,
      };
    };
    const items = [...document.querySelectorAll<HTMLElement>('nav button')];
    const active = items.filter((el) => el.getAttribute('aria-current') === 'page');
    const idle = items.find((el) => el.getAttribute('aria-current') !== 'page');
    return {
      count: active.length,
      active: active[0] ? describe(active[0]) : null,
      idle: idle ? describe(idle) : null,
    };
  });
  const problems: string[] = [];
  if (menu.count !== 1) problems.push(`${slug}: ${menu.count} itens de menu ativos`);
  // Sem a cor, o item ativo precisa diferir dos outros em peso da fonte, espessura da borda ou sublinhado.
  if (JSON.stringify(menu.active) === JSON.stringify(menu.idle)) {
    problems.push(`${slug}: item ativo do menu igual aos outros sem cor ${JSON.stringify(menu.active)}`);
  }
  problems.push(...outlineProblems(slug, await tabThrough(page)));
  return { problems, menu };
}

/** zoomProblems audits the open screen at the current zoom. */
async function zoomProblems(page: Page, slug: string): Promise<string[]> {
  const problems: string[] = [];
  const layout = await page.evaluate(() => ({
    viewport: document.documentElement.clientWidth,
    page: document.documentElement.scrollWidth,
  }));
  if (layout.page > layout.viewport) problems.push(`${slug}: rolagem horizontal da página ${JSON.stringify(layout)}`);

  const lap = await tabThrough(page);
  problems.push(...outlineProblems(slug, lap));
  for (const stop of lap.stops) {
    const label = `${slug}: ${stop.tag} "${stop.name}"`;
    if (!stop.visible) problems.push(`${label} fora da tela ao receber foco`);
    if (stop.covered) problems.push(`${label} coberto por outro elemento ao receber foco`);
  }

  // Todo controle visível e habilitado precisa ser alcançado por Tab.
  const unreachable = await page.evaluate((selector) => {
    return (
      [...document.querySelectorAll<HTMLElement>(selector)]
        .filter((el) => {
          const r = el.getBoundingClientRect();
          return r.width > 0 && r.height > 0 && !el.hasAttribute('disabled') && !el.closest('[hidden], [inert]');
        })
        .filter((el) => !el.hasAttribute('data-e2e-reached'))
        // Em grupo de rádios, Tab para no marcado; os demais se alcançam com as setas.
        .filter((el) => !(el instanceof HTMLInputElement && el.type === 'radio' && el.name !== ''))
        .map((el) => el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 40) ?? el.tagName)
    );
  }, FOCUSABLE);
  if (unreachable.length > 0) problems.push(`${slug}: não alcançados por Tab: ${unreachable.join(', ')}`);
  return problems;
}

async function forcedColorsOn(page: Page): Promise<void> {
  // Controle: sem a emulação o modo está desligado; assim o teste não passa à toa.
  expect(await page.evaluate(() => matchMedia('(forced-colors: active)').matches)).toBe(false);
  await page.emulateMedia({ forcedColors: 'active' });
  expect(await page.evaluate(() => matchMedia('(forced-colors: active)').matches)).toBe(true);
}

async function zoomTo200(app: Desktop['app'], page: Page): Promise<void> {
  const before = await page.evaluate(() => document.documentElement.clientWidth);
  const applied = await setWindow(app, 2);
  expect(applied.zoom, 'Electron aplicou o fator de zoom').toBe(2);
  // Controle: a 200% a largura em pixels CSS cai pela metade; sem isso o zoom não estava ativo.
  await expect
    .poll(() => page.evaluate(() => document.documentElement.clientWidth), { message: 'largura CSS a 200%' })
    .toBeLessThanOrEqual(Math.ceil(before / 2) + 20);
  expect(await page.evaluate(() => window.devicePixelRatio)).toBeGreaterThanOrEqual(2);
}

test('a11y display: alto contraste emulado mostra foco e item ativo em todas as telas', async ({
  desktop,
}, testInfo) => {
  const { page, app } = desktop;
  await setWindow(app, 1);
  await onboard(page);
  await forcedColorsOn(page);

  const problems: string[] = [];
  const menus: Record<string, unknown> = {};
  for (const [slug, key] of screens) {
    await openScreen(page, key);
    const result = await forcedColorsProblems(page, slug);
    problems.push(...result.problems);
    menus[slug] = result.menu;
    await capture(app, testInfo.outputPath(`forced-colors-${slug}.png`));
  }
  writeFileSync(testInfo.outputPath('forced-colors-menu.json'), JSON.stringify(menus, null, 2));
  expect(problems, 'achados em alto contraste').toEqual([]);
});

test('a11y display: zoom de 200% sem rolagem horizontal e com foco visível em todas as telas', async ({
  desktop,
}, testInfo) => {
  const { page, app } = desktop;
  const normal = await setWindow(app, 1);
  expect(normal.content[0], 'janela de 1440 px').toBeGreaterThanOrEqual(1400);
  await onboard(page);
  await zoomTo200(app, page);

  const problems: string[] = [];
  for (const [slug, key] of screens) {
    await openScreen(page, key);
    problems.push(...(await zoomProblems(page, slug)));
    await capture(app, testInfo.outputPath(`zoom200-${slug}.png`));
  }
  expect(problems, 'achados a 200% de zoom').toEqual([]);
});

// Prova de que a auditoria acima acusa defeito: injeta CSS que quebra o foco e a largura e espera os achados.
test('a11y display: a auditoria acusa foco sem contorno e rolagem horizontal', async ({ desktop }) => {
  const { page, app } = desktop;
  await setWindow(app, 1);
  await onboard(page);
  await forcedColorsOn(page);
  await openScreen(page, 'navApprovals');
  const inject = (css: string) =>
    page.evaluate((rules) => {
      const sheet = new CSSStyleSheet();
      sheet.replaceSync(rules);
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
    }, css);

  await inject(
    '* { outline: none !important; } nav button { font-weight: 400 !important; border-width: 1px !important; }',
  );
  const broken = await forcedColorsProblems(page, 'approvals');
  expect(broken.problems.some((p) => p.includes('sem contorno de foco'))).toBe(true);
  expect(broken.problems.some((p) => p.includes('item ativo do menu igual'))).toBe(true);

  await zoomTo200(app, page);
  await inject('html { min-width: 1500px; }');
  expect((await zoomProblems(page, 'approvals')).some((p) => p.includes('rolagem horizontal'))).toBe(true);
});

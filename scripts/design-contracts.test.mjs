import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const read = (file) => readFileSync(path.join(root, file), 'utf8');
const json = (file) => JSON.parse(read(file));
const theme = 'packages/ui/src/styles/theme.css';

function sources(dir) {
  return readdirSync(path.join(root, dir), { withFileTypes: true }).flatMap((entry) => {
    const file = `${dir}/${entry.name}`;
    if (entry.isDirectory()) return ['test', '__tests__', 'node_modules'].includes(entry.name) ? [] : sources(file);
    return /\.(tsx?|css)$/.test(file) && !/\.(test|spec|d)\.tsx?$/.test(file) ? [file] : [];
  });
}

function violations(text) {
  const clean = text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:])\/\/.*$/gm, '$1');
  const patterns = [
    /#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{4}|[0-9a-f]{3})\b/gi,
    /\b(?:rgba?|hsla?|hwb|oklch|oklab|lch|lab)\s*\(/gi,
    /(?:^|[\s"'():])(?:bg|text|border|ring|outline|fill|stroke|from|via|to)-(?:black|white|(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3})\b/gm,
  ];
  return patterns.flatMap((pattern, index) => {
    // A sample audit identifier in display text is not a color declaration.
    const source = index === 0 ? clean.replace(/\baudit_log #\d+\b/g, 'audit_log ID') : clean;
    return source.match(pattern) ?? [];
  });
}

test('color guard detects hardcoded colors, not semantic utilities', () => {
  for (const sample of ['bg-[#fff]', 'text-red-500', 'color: rgba(1, 2, 3, .5);', 'fill="#112233"']) {
    assert.ok(violations(sample).length, sample);
  }
  assert.deepEqual(violations('bg-card text-ink border-line var(--cl-ink) /* #175 */'), []);
  assert.deepEqual(violations('detail="audit_log #418"'), []);
  assert.ok(violations('detail="audit_log #418" className="bg-[#418]"').length);
});

test('web, desktop and UI kit do not introduce raw colors outside the shared theme', () => {
  const dirs = ['apps/web/src', 'apps/desktop/src/renderer', 'apps/desktop/src/lib', 'packages/ui/src'];
  const offenders = dirs
    .flatMap(sources)
    .filter((file) => file !== theme)
    .flatMap((file) => {
      return violations(read(file)).map((value) => `${file}: ${value.trim()}`);
    });
  assert.deepEqual(offenders, []);
});

test('official Figma pages and frame IDs remain traceable', () => {
  const manifest = json('packages/tokens/figma-manifest.json');
  assert.equal(manifest.designFile.fileKey, 'vnna5rthWR8aXWBRYo85Tb');
  assert.deepEqual(manifest.pages, { designSystem: '0:1', desktop: '6:2', mobile: '6:3' });
  const contract = read('design.md');
  const matrix = read('DEV/DESIGN_TRACEABILITY.md');
  for (const id of Object.values(manifest.pages)) {
    assert.ok(contract.includes(`node-id=${id.replace(':', '-')}`), id);
  }
  for (const frames of Object.values(manifest.screens)) {
    for (const id of Object.values(frames)) assert.ok(matrix.includes(`| ${id} |`), id);
  }
  assert.ok(contract.includes(theme));
  assert.ok(existsSync(path.join(root, theme)));
  assert.match(read('AGENTS.md'), /design\.md/);
  assert.match(read('apps/desktop/src/lib/index.ts'), /export \* from '@calango\/ui'/);
  assert.match(read('apps/desktop/src/renderer/app.css'), /@calango\/ui\/styles\/theme\.css/);
  assert.match(read('apps/web/src/styles.css'), /@calango\/ui\/styles\/theme\.css/);
  for (const file of ['apps/desktop/package.json', 'apps/web/package.json']) {
    assert.ok(json(file).dependencies['@calango/ui'], file);
  }
});

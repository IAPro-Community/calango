import { readFileSync, realpathSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Plugin } from 'vite';

const root = fileURLToPath(new URL('../../', import.meta.url));

// Explicit publication allowlist: never include an untracked local file via a glob.
// The independent bundle test walks the canonical tree in CI, so adding a tracked
// notice without publishing it fails. No duplicate text is stored here.
const files = [
  'NOTICE',
  'LICENSE',
  'third_party/npm/@fontsource-variable/bricolage-grotesque/LICENSE',
  'third_party/npm/@fontsource-variable/instrument-sans/LICENSE',
  'third_party/npm/@fontsource-variable/jetbrains-mono/LICENSE',
  'third_party/npm/@iapro-community/sdk-react/LICENSE',
  'third_party/npm/@iapro-community/sdk-react/NOTICE',
  'third_party/npm/@radix-ui/react-compose-refs/LICENSE',
  'third_party/npm/@radix-ui/react-slot/LICENSE',
  'third_party/npm/@vscode/diff/LICENSE',
  'third_party/npm/@xterm/addon-fit/LICENSE',
  'third_party/npm/@xterm/xterm/LICENSE',
  'third_party/npm/class-variance-authority/LICENSE',
  'third_party/npm/clsx/license',
  'third_party/npm/dompurify/LICENSE',
  'third_party/npm/dompurify/LICENSE-MPL',
  'third_party/npm/jsqr/LICENSE',
  'third_party/npm/marked/LICENSE.md',
  'third_party/npm/monaco-editor/LICENSE',
  'third_party/npm/monaco-editor/ThirdPartyNotices.txt',
  'third_party/npm/qrcode-generator/LICENSE',
  'third_party/npm/react-dom/LICENSE',
  'third_party/npm/react/LICENSE',
  'third_party/npm/scheduler/LICENSE',
  'third_party/npm/tailwind-merge/LICENSE.md',
  'third_party/npm/tailwindcss/LICENSE',
];

export function webLegal(): Plugin {
  return {
    name: 'calango-web-legal',
    apply: 'build',
    generateBundle() {
      const links = files.map((name) => {
        const file = name.endsWith('.txt') ? name : `${name}.txt`;
        const source = resolve(root, name);
        if (realpathSync(source) !== resolve(realpathSync(root), name)) throw new Error(`Unexpected symlink: ${name}`);
        this.emitFile({ type: 'asset', fileName: `legal/${file}`, source: readFileSync(source) });
        return `<li><a href="${file}">${name}</a></li>`;
      });
      this.emitFile({
        type: 'asset',
        fileName: 'legal/notices.html',
        source: `<!doctype html><html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Avisos e licenças | Calango</title><main><h1>Avisos e licenças</h1><ul>${links.join('\n')}</ul></main></html>\n`,
      });
    },
  };
}

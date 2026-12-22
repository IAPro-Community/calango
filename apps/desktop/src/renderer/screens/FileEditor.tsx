import { useEffect, useRef } from 'react';
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api';
import 'monaco-editor/esm/vs/basic-languages/monaco.contribution';
import editorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker';
import { Button } from '@';
import type { Translate } from '../i18n';

// Language mapping for the editor (#85). Unknown extensions use plaintext.
const LANGUAGE_BY_EXT: Record<string, string> = {
  ts: 'typescript',
  tsx: 'typescript',
  js: 'javascript',
  jsx: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  json: 'json',
  md: 'markdown',
  go: 'go',
  rs: 'rust',
  py: 'python',
  sh: 'shell',
  bash: 'shell',
  yaml: 'yaml',
  yml: 'yaml',
  css: 'css',
  html: 'html',
  sql: 'sql',
  toml: 'ini',
};

export function languageOf(path: string): string {
  const ext = path.split('.').pop()?.toLowerCase() ?? '';
  return LANGUAGE_BY_EXT[ext] ?? 'plaintext';
}

let workerConfigured = false;
function configureWorkers(): void {
  if (workerConfigured) return;
  workerConfigured = true;
  const scope = globalThis as unknown as {
    MonacoEnvironment?: { getWorker: () => Worker };
  };
  scope.MonacoEnvironment = {
    getWorker: () => new editorWorker(),
  };
}

export interface FileEditorProps {
  path: string;
  value: string;
  t: Translate;
  dirty: boolean;
  saving: boolean;
  onSave: () => void;
  onReload: () => void;
  onChange: (value: string) => void;
}

/** FileEditor renders one worktree file in Monaco (#85). It never reads files itself. */
export function FileEditor({ path, value, t, dirty, saving, onSave, onReload, onChange }: FileEditorProps) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const editorRef = useRef<monaco.editor.IStandaloneCodeEditor | null>(null);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;
  const initialValueRef = useRef(value);

  useEffect(() => {
    configureWorkers();
    const host = hostRef.current;
    if (host === null) return;
    const editor = monaco.editor.create(host, {
      value: initialValueRef.current,
      language: languageOf(path),
      automaticLayout: true,
      minimap: { enabled: false },
      fontSize: 13,
      scrollBeyondLastLine: false,
      theme: 'vs-dark',
      fixedOverflowWidgets: true,
    });
    editorRef.current = editor;
    const sub = editor.onDidChangeModelContent(() => {
      onChangeRef.current(editor.getValue());
    });
    return () => {
      sub.dispose();
      editor.dispose();
      editorRef.current = null;
    };
  }, [path]);

  useEffect(() => {
    const editor = editorRef.current;
    if (editor !== null && editor.getValue() !== value) {
      editor.setValue(value);
    }
  }, [value]);

  return (
    <div className="flex min-h-0 flex-col gap-2xs">
      <div className="flex items-center justify-between gap-sm">
        <span className="font-mono text-[12px] text-ink-soft break-all">
          {path}
          {dirty ? ' *' : ''}
        </span>
        <div className="flex gap-2xs">
          <Button variant="ghost" size="sm" onClick={onReload} disabled={saving}>
            {t('fileReload')}
          </Button>
          <Button size="sm" onClick={onSave} disabled={!dirty || saving}>
            {saving ? t('commonLoading') : t('fileSave')}
          </Button>
        </div>
      </div>
      <div ref={hostRef} className="h-[420px] w-full overflow-hidden rounded-sm border border-line" />
    </div>
  );
}

/** base64ToText decodes a base64 payload as UTF-8 text without losing bytes. */
export function base64ToText(base64: string): string {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return new TextDecoder().decode(bytes);
}

/** textToBase64 encodes UTF-8 text as base64. */
export function textToBase64(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

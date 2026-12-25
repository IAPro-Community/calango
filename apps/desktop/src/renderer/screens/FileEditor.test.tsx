import { act, fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { tr } from '../test/fakes';
import { FileEditor } from './FileEditor';

const model = vi.hoisted(() => {
  let live = '';
  let changed = () => {};
  const edit = (v: string) => {
    live = v;
    changed();
  };
  return {
    edit,
    create: (_host: HTMLElement, options: { value: string }) => {
      live = options.value;
      return {
        getValue: () => live,
        setValue: edit,
        onDidChangeModelContent(cb: () => void) {
          changed = cb;
          return { dispose: () => {} };
        },
        dispose: () => {},
      };
    },
  };
});

vi.mock('monaco-editor/editor/editor.api', () => ({ editor: { create: model.create } }));
vi.mock('monaco-editor/basic-languages/monaco.contribution', () => ({}));
vi.mock('monaco-editor/editor/editor.worker?worker', () => ({ default: class {} }));

it('does not replay a delayed React echo over rapid Monaco edits; Save snapshots the live model', () => {
  const base = 'olá\r\nação\r\n';
  const props = {
    path: 'x.txt',
    value: base,
    t: tr('en'),
    dirty: true,
    saving: false,
    onSave: vi.fn(),
    onReload: vi.fn(),
    onChange: vi.fn(),
  };
  const ui = render(<FileEditor {...props} />);
  act(() => {
    model.edit(base + 'f');
    model.edit(base + 'fi');
    model.edit(base + 'fim');
  });
  ui.rerender(<FileEditor {...props} value={base + 'f'} />);
  expect(props.onChange.mock.calls.map(([value]) => value)).toEqual([base + 'f', base + 'fi', base + 'fim']);
  fireEvent.click(screen.getByRole('button', { name: props.t('fileSave') }));
  expect(props.onSave).toHaveBeenCalledWith(base + 'fim');
});

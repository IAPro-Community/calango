import { render, type RenderResult } from '@testing-library/react';
import type { ReactElement } from 'react';
import { ConnectionProvider } from '../connection';
import { LocaleProvider } from '../i18n';
import { createFakeStream } from './fakeStream';

export interface RenderOptions {
  stream?: ReturnType<typeof createFakeStream>;
}

/** renderWithProviders mounts a screen with the real i18n and connection context. */
export function renderWithProviders(
  ui: ReactElement,
  options: RenderOptions = {},
): RenderResult & { stream: ReturnType<typeof createFakeStream> } {
  const stream = options.stream ?? createFakeStream();
  const result = render(
    <LocaleProvider>
      <ConnectionProvider openStream={stream.open}>{ui}</ConnectionProvider>
    </LocaleProvider>,
  );
  return { ...result, stream };
}

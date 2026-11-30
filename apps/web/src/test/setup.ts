import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach, beforeEach, vi } from 'vitest';

// O cadastro tem pt-BR, en e es; os testes fixam pt-BR para conferir o texto real da UI.
beforeEach(() => {
  window.localStorage.setItem('calango.locale', 'pt-BR');
});

// jsdom não tem WebSocket; o shell abre um ao montar. O stub nunca dispara eventos, então a
// conexão fica em "connecting" nos testes que não injetam um stream falso.
class IdleWebSocket {
  onopen: (() => void) | null = null;
  onmessage: ((event: MessageEvent<string>) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  close(): void {}
}

vi.stubGlobal('WebSocket', IdleWebSocket);

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  delete document.documentElement.dataset.theme;
  vi.unstubAllGlobals();
  vi.stubGlobal('WebSocket', IdleWebSocket);
});

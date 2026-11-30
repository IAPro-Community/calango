import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// Testes do cliente Web (#205/#206). jsdom faz o papel do navegador; a sessão, o fetch e o
// WebSocket são fakes tipados de src/test, como no renderer do desktop.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['src/test/setup.ts'],
    restoreMocks: true,
  },
});

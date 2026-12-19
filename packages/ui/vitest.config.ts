import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// Tests of the shared kit (issue #180) and of the theme hook. They run in jsdom, without
// Electron, so the same suite covers the desktop and the web renderers.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['src/test/setup.ts'],
    restoreMocks: true,
  },
});
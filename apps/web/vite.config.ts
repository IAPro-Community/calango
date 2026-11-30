import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

// O Web é servido pelo daemon em /web/ (#204), na mesma origem da API: é isso que permite
// cookie de sessão HttpOnly e WebSocket sem CORS. Em `npm run dev`, o proxy encaminha /v1
// para o daemon local.
export default defineConfig({
  base: '/web/',
  plugins: [react(), tailwindcss()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    target: 'es2022',
    sourcemap: false,
  },
  server: {
    port: 5174,
    proxy: {
      '/v1': { target: 'http://127.0.0.1:7317', changeOrigin: false, ws: true },
    },
  },
});

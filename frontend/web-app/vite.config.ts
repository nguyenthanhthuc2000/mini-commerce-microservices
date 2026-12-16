import { fileURLToPath } from 'node:url';

import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    port: 5173,
    // Same origin as in production: the API is always reached through the gateway
    proxy: { '/api': process.env.GATEWAY_URL ?? 'http://localhost' },
  },
});

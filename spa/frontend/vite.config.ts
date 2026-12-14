import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import {defineConfig} from 'vite';

// The compose service that runs the Go server.
const backend = 'http://app:8080';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: '../internal/static/dist',
    // public/.gitkeep is copied back after the empty, keeping the embed dir tracked.
    emptyOutDir: true,
  },
  server: {
    host: true,
    port: 5173,
    strictPort: true,
    allowedHosts: ['vite'],
    proxy: {
      '/api': {target: backend},
      '/healthz': {target: backend},
    },
  },
});

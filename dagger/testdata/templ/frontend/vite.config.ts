import react from '@vitejs/plugin-react';
import {defineConfig} from 'vite';

export default defineConfig({
  base: '/static/',
  plugins: [react()],
  build: {
    outDir: '../internal/static/dist',
    emptyOutDir: true,
    manifest: true,
    rolldownOptions: {
      input: {islands: 'src/islands/main.tsx'},
    },
  },
});

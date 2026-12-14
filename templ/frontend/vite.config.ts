import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import {defineConfig} from 'vite';
import type {Plugin} from 'vite';

// The compose service that runs the Go server.
const backend = 'http://app:8080';

// The Go app POSTs here once it listens again after an air rebuild. Vite
// loses its watch on templ files outside its root after the first save, so
// drop the cached CSS for Tailwind to rescan, then reload the browsers.
function goReload(): Plugin {
  return {
    name: 'go-reload',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use('/__dev/reload', (_req, res) => {
        const graph = server.environments.client.moduleGraph;
        for (const mod of graph.idToModuleMap.values()) {
          if (mod.id && /\.css($|\?)/.test(mod.id)) graph.invalidateModule(mod);
        }
        server.ws.send({type: 'full-reload', path: '*'});
        res.end('ok');
      });
    },
  };
}

export default defineConfig({
  base: '/static/',
  plugins: [react(), tailwindcss(), goReload()],
  build: {
    outDir: '../internal/static/dist',
    // public/.gitkeep is copied back after the empty, keeping the embed dir tracked.
    emptyOutDir: true,
    manifest: true,
    rolldownOptions: {
      input: ['src/main.ts', 'src/app.css'],
      onLog(level, log, handler) {
        // htmx's ESM build uses eval on purpose.
        if (log.code === 'EVAL' && log.id?.includes('htmx.org')) return;
        handler(level, log);
      },
    },
  },
  server: {
    host: true,
    port: 5173,
    strictPort: true,
    // The app container calls http://vite:5173/__dev/reload.
    allowedHosts: ['vite'],
    // Vite serves /static/ itself and hands everything else to Go.
    proxy: {
      '^/(?!static/|__dev/)': {target: backend, ws: true},
    },
  },
});

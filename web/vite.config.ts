import path from 'node:path';
import { fileURLToPath } from 'node:url';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const apiTarget = process.env.WAYGATE_API_URL || 'http://127.0.0.1:8090';
const rawBasePath = process.env.VITE_BASE_PATH?.trim() || '/';
const basePath = rawBasePath.endsWith('/') ? rawBasePath : `${rawBasePath}/`;

export default defineConfig({
  cacheDir: path.resolve(__dirname, 'node_modules/.vite'),
  plugins: [react(), tailwindcss()],
  base: basePath,
  resolve: {
    alias: {
      '@': path.resolve(__dirname, 'src'),
    },
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: false, // Preserves Host for internal/auth/csrf.go ValidateSameOrigin
        ws: false,
      },
    },
  },
  preview: {
    host: '127.0.0.1',
    port: 4173,
    strictPort: true,
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: false,
        ws: false,
      },
    },
  },
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
    emptyOutDir: true,
    sourcemap: false,
    // public/ only holds dev-only MSW mockServiceWorker.js; exclude it from production go:embed builds.
    copyPublicDir: process.env.VITE_API_MOCKS === 'on',
    assetsInlineLimit: 0, // Keep .woff2 fonts as /assets/*.woff2 files (CSP font-src 'self')
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: 'vendor-react',
              test: /[\\/]node_modules[\\/](?:react|react-dom|scheduler)[\\/]/,
              priority: 40,
            },
            {
              name: 'vendor-tanstack',
              test: /[\\/]node_modules[\\/]@tanstack[\\/]/,
              priority: 35,
            },
            {
              name: 'vendor-charts',
              test: /[\\/]node_modules[\\/](?:recharts|d3-[^\\/]+|victory-vendor)[\\/]/,
              priority: 30,
            },
            {
              name: 'vendor-zod',
              test: /[\\/]node_modules[\\/]zod[\\/]/,
              priority: 28,
            },
            {
              name: 'vendor-ui',
              test: /[\\/]node_modules[\\/](?:@ui-sdk|lucide-react|@dnd-kit)[\\/]/,
              priority: 25,
            },
            {
              name: 'i18n-en',
              test: /[\\/]src[\\/]i18n[\\/]locales[\\/]en[\\/]/,
              priority: 20,
            },
            {
              name: 'i18n-ru',
              test: /[\\/]src[\\/]i18n[\\/]locales[\\/]ru[\\/]/,
              priority: 20,
            },
            {
              name: 'common-ui',
              test: /[\\/]src[\\/]common[\\/]ui[\\/]/,
              priority: 15,
            },
            {
              name: 'module-nodes',
              test: /[\\/]src[\\/]modules[\\/]nodes[\\/]/,
              priority: 10,
            },
            {
              name: 'module-chains',
              test: /[\\/]src[\\/]modules[\\/]chains[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
});

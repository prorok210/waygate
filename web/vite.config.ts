import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import zlib from 'node:zlib';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const brotliCompressAsync = promisify(zlib.brotliCompress);

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const apiTarget = process.env.WAYGATE_API_URL || 'http://127.0.0.1:8090';
const rawBasePath = process.env.VITE_BASE_PATH?.trim() || '/';
const basePath = rawBasePath.endsWith('/') ? rawBasePath : `${rawBasePath}/`;

const COMPRESSIBLE_EXTS = new Set(['.html', '.js', '.mjs', '.css', '.svg', '.json']);
const MIN_COMPRESS_BYTES = 256;

async function walkFiles(dir: string): Promise<string[]> {
  const entries = await fs.readdir(dir, { withFileTypes: true });
  const out: string[] = [];
  for (const entry of entries) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...(await walkFiles(full)));
    } else if (entry.isFile()) {
      out.push(full);
    }
  }
  return out;
}

function precompressBrotliPlugin(): Plugin {
  let outDir = path.resolve(__dirname, 'dist');
  return {
    name: 'waygate-precompress-brotli',
    apply: 'build',
    configResolved(config) {
      outDir = path.resolve(config.root, config.build.outDir);
    },
    async closeBundle() {
      let files: string[];
      try {
        files = await walkFiles(outDir);
      } catch {
        return;
      }
      await Promise.all(
        files.map(async (filePath) => {
          const ext = path.extname(filePath).toLowerCase();
          if (!COMPRESSIBLE_EXTS.has(ext)) return;
          const raw = await fs.readFile(filePath);
          if (raw.byteLength < MIN_COMPRESS_BYTES) return;
          const compressed = await brotliCompressAsync(raw, {
            params: {
              [zlib.constants.BROTLI_PARAM_QUALITY]: 11,
              [zlib.constants.BROTLI_PARAM_MODE]: zlib.constants.BROTLI_MODE_TEXT,
            },
          });
          if (compressed.byteLength < raw.byteLength) {
            await fs.writeFile(`${filePath}.br`, compressed);
          }
        }),
      );
    },
  };
}

const PRIMARY_FONT_PRELOADS = ['IBMPlexSans-Regular.woff2', 'IBMPlexSans-Medium.woff2'];

function rewriteFontPreloadsPlugin(): Plugin {
  return {
    name: 'waygate-rewrite-font-preloads',
    apply: 'build',
    transformIndexHtml(html, ctx) {
      if (!ctx.bundle) return html;
      let next = html;
      for (const fileName of PRIMARY_FONT_PRELOADS) {
        const stem = fileName.replace(/\.woff2$/, '');
        const emitted = Object.keys(ctx.bundle).find(
          (key) => key.endsWith('.woff2') && path.basename(key).startsWith(`${stem}-`),
        );
        if (!emitted) continue;
        const resolvedHref = `${basePath}${emitted.replace(/^\/+/, '')}`;
        next = next.replaceAll(`/src/assets/fonts/${fileName}`, resolvedHref);
      }
      return next;
    },
  };
}

function copyThemeInitPlugin(): Plugin {
  const srcPath = path.resolve(__dirname, 'public/theme-init.js');
  return {
    name: 'waygate-copy-theme-init',
    apply: 'build',
    async generateBundle() {
      const source = await fs.readFile(srcPath, 'utf8');
      this.emitFile({ type: 'asset', fileName: 'theme-init.js', source });
    },
  };
}

export default defineConfig({
  cacheDir: path.resolve(__dirname, 'node_modules/.vite'),
  plugins: [
    react(),
    tailwindcss(),
    rewriteFontPreloadsPlugin(),
    copyThemeInitPlugin(),
    precompressBrotliPlugin(),
  ],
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
    // public/ holds dev-only MSW mockServiceWorker.js; theme-init.js is emitted explicitly via copyThemeInitPlugin.
    copyPublicDir: process.env.VITE_API_MOCKS === 'on',
    assetsInlineLimit: 0, // Keep .woff2 fonts as /assets/*.woff2 files (CSP font-src 'self')
    rolldownOptions: {
      output: {
        codeSplitting: {
          includeDependenciesRecursively: false,
          groups: [
            {
              name: 'vendor-react',
              test: /[\\/]node_modules[\\/](?:react|react-dom|scheduler|use-sync-external-store)[\\/]/,
              priority: 40,
            },
            {
              name: 'vendor-tanstack-form',
              test: /[\\/]node_modules[\\/]@tanstack[\\/](?:react-form|form-core)[\\/]/,
              priority: 37,
            },
            {
              name: 'vendor-tanstack',
              test: /[\\/]node_modules[\\/]@tanstack[\\/]/,
              priority: 35,
            },
            {
              name: 'vendor-base-ui-core',
              test: /[\\/]node_modules[\\/](?:@base-ui[\\/]react[\\/](?:button|input|radio|radio-group|use-render|merge-props|field|fieldset|tooltip[\\/]trigger[\\/]TooltipTriggerDataAttributes|internals[\\/](?!useAnchorPositioning)|utils[\\/](?!popups(?:[\\/]|$)|isKeyboardOpen\.)|utils[\\/]popups[\\/](?:element|constants|popupStateMapping|CommonPopupDataAttributes|CommonTriggerDataAttributes|event)\.)|@base-ui[\\/]utils[\\/]|@floating-ui[\\/]utils[\\/])/,
              priority: 31,
            },
            {
              name: 'vendor-base-ui-overlays',
              test: /[\\/]node_modules[\\/](?:@base-ui|@floating-ui|tabbable|reselect)[\\/]/,
              priority: 30,
            },
            {
              name: 'vendor-icons',
              test: /[\\/]node_modules[\\/]lucide-react[\\/]/,
              priority: 29,
            },
            {
              name: 'vendor-zod',
              test: /[\\/]node_modules[\\/]zod(?:[\\/]|$)/,
              priority: 28,
            },
            {
              name: 'vendor-dnd',
              test: /[\\/]node_modules[\\/]@dnd-kit[\\/]/,
              priority: 26,
            },
            {
              name: 'common-ui-charts',
              test: /[\\/]src[\\/]common[\\/]ui[\\/]TelemetryChart[\\/]/,
              priority: 22,
            },
            {
              name: 'common-ui-core',
              test: /(?:[\\/]node_modules[\\/](?:clsx|tailwind-merge)[\\/]|[\\/]src[\\/]common[\\/](?:cn\.ts|hooks[\\/]useReducedMotion\.ts|ui[\\/](?:Button|buttonStyles|InlineAlertBanner|LiveDot|Pill|pillTypography|SecretInput|SegmentedControl|StatusBadge)\.tsx?|ui[\\/]icons[\\/](?:ActionIcons|BrandMark|StatusCoreIcons|types)\.tsx?)$)/,
              priority: 21,
            },
            {
              name: 'i18n-core-en',
              test: /[\\/]src[\\/]i18n[\\/]locales[\\/]en[\\/](?:core|common|auth|nav)\.ts$/,
              priority: 22,
            },
            {
              name: 'i18n-core-ru',
              test: /[\\/]src[\\/]i18n[\\/]locales[\\/]ru[\\/](?:core|common|auth|nav)\.ts$/,
              priority: 22,
            },
            {
              name: 'module-core-form-xray',
              test: /[\\/]src[\\/]modules[\\/]node-config[\\/]ui[\\/]NodeConfigWorkbench[\\/]Xray.*\.tsx$/,
              priority: 16,
            },
            {
              name: 'module-core-form-singbox',
              test: /[\\/]src[\\/]modules[\\/]node-config[\\/]ui[\\/]NodeConfigWorkbench[\\/]Singbox.*\.tsx$/,
              priority: 16,
            },
            {
              name: 'module-core-form-haproxy',
              test: /[\\/]src[\\/]modules[\\/]node-config[\\/]ui[\\/]NodeConfigWorkbench[\\/]HAProxy(?:CoreFormSections|FrontendsSection|LimitsSection|RoutingSection)\.tsx$/,
              priority: 16,
            },
            {
              name: 'module-node-config-workbench',
              test: /[\\/]src[\\/]modules[\\/]node-config[\\/]ui[\\/]NodeConfigWorkbench[\\/]/,
              priority: 14,
            },
            {
              name: 'module-node-config',
              test: /[\\/]src[\\/]modules[\\/]node-config[\\/]/,
              priority: 12,
            },
            {
              name: 'module-node-enrollment',
              test: /[\\/]src[\\/]modules[\\/]node-enrollment[\\/]/,
              priority: 12,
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

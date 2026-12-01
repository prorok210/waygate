import js from '@eslint/js';
import eslintConfigPrettier from 'eslint-config-prettier';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';

const NO_DEEP_MODULE_IMPORTS = {
  group: ['@/modules/*/*', '@/modules/*/**'],
  message: 'Import from the module public barrel (`@/modules/<name>`), not internal subpaths.',
};

const NO_RADIX_OUTSIDE_UI = {
  name: 'radix-ui',
  message: 'Confine radix-ui imports to `src/common/ui/` primitives.',
};

const NO_EFFECTS_IN_VIEW = {
  name: 'react',
  importNames: ['useEffect', 'useLayoutEffect'],
  message: 'Presentational UI and pages must not call effects; move effects into `hooks/`.',
};

const NO_API_CLIENT_IN_VIEW = {
  name: '@/api/client',
  message: 'Use module api/ + hooks/, not apiClient directly in UI.',
};

export default tseslint.config(
  {
    ignores: [
      'dist',
      'coverage',
      'node_modules',
      'playwright-report',
      'test-results',
      'src/api/schema.generated.ts',
    ],
  },
  {
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      ecmaVersion: 2023,
    },
    plugins: {
      'react-hooks': reactHooks,
      'react-refresh': reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
      '@typescript-eslint/consistent-type-imports': ['error', { prefer: 'type-imports' }],
    },
  },
  // Unmigrated legacy paths: warn-level boundary reminders until WP2-WP6 delete shims
  {
    files: ['src/features/**/*.{ts,tsx}', 'src/components/**/*.{ts,tsx}', 'src/app/**/*.{ts,tsx}'],
    ignores: ['src/**/__tests__/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'warn',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [NO_DEEP_MODULE_IMPORTS],
        },
      ],
    },
  },
  // Pure api/ layer (no React, no UI, no common/i18n/modules/pages/app).
  // Temporary WP1 shims (src/api/queries.ts, src/api/sse.ts) are ignored until WP6 removes them.
  {
    files: ['src/api/**/*.{ts,tsx}'],
    ignores: ['src/api/__tests__/**', 'src/api/queries.ts', 'src/api/sse.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: ['react', 'react-dom', 'radix-ui', '@tanstack/react-query', 'react-router-dom'],
          patterns: [
            '@/common',
            '@/common/*',
            '@/i18n',
            '@/i18n/*',
            '@/modules/*',
            '@/pages/*',
            '@/app',
            '@/app/*',
          ],
        },
      ],
    },
  },
  // Domain-agnostic common/ utilities & hooks (no radix-ui, no common/ui, no api/i18n/modules/pages/app)
  {
    files: ['src/common/**/*.{ts,tsx}'],
    ignores: ['src/common/ui/**/*.{ts,tsx}', 'src/common/**/__tests__/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [
            '@/common/ui',
            '@/common/ui/*',
            '@/api',
            '@/api/*',
            '@/i18n',
            '@/i18n/*',
            '@/modules/*',
            '@/pages/*',
            '@/app',
            '@/app/*',
          ],
        },
      ],
    },
  },
  // Domain-agnostic common/ui/ (ONLY layer allowed to import radix-ui; no effects; no api/i18n/modules/pages/app)
  {
    files: ['src/common/ui/**/*.{ts,tsx}'],
    ignores: ['src/common/ui/**/__tests__/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_EFFECTS_IN_VIEW],
          patterns: [
            '@/api',
            '@/api/*',
            '@/i18n',
            '@/i18n/*',
            '@/modules/*',
            '@/pages/*',
            '@/app',
            '@/app/*',
          ],
        },
      ],
    },
  },
  // Localization layer (only LangSwitcher may import common/ui)
  {
    files: ['src/i18n/**/*.{ts,tsx}'],
    ignores: ['src/i18n/__tests__/**', 'src/i18n/LangSwitcher.tsx', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [
            '@/common/ui',
            '@/common/ui/*',
            '@/api/*',
            '@/modules/*',
            '@/pages/*',
            '@/app',
            '@/app/*',
          ],
        },
      ],
    },
  },
  {
    files: ['src/i18n/LangSwitcher.tsx'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI, NO_EFFECTS_IN_VIEW],
          patterns: ['@/api/*', '@/modules/*', '@/pages/*', '@/app', '@/app/*'],
        },
      ],
    },
  },
  // Pure module model/ (framework-free)
  {
    files: ['src/modules/*/model/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: ['react', 'radix-ui', '@tanstack/react-query', 'react-router-dom'],
          patterns: [
            NO_DEEP_MODULE_IMPORTS,
            '@/common/ui',
            '@/common/ui/*',
            '@/api/client',
            '@/pages/*',
            '@/app',
            '@/app/*',
          ],
        },
      ],
    },
  },
  // Module api/ (no React, no UI, no pages/app)
  {
    files: ['src/modules/*/api/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: ['react', 'react-dom', NO_RADIX_OUTSIDE_UI],
          patterns: [
            NO_DEEP_MODULE_IMPORTS,
            '@/common/ui',
            '@/common/ui/*',
            {
              group: ['@/pages', '@/pages/*', '@/app', '@/app/*'],
              message: 'Modules cannot import from `pages/` or `app/`.',
            },
          ],
        },
      ],
    },
  },
  // Module hooks/ (cannot import radix-ui, pages/, or app/)
  {
    files: ['src/modules/*/hooks/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [
            NO_DEEP_MODULE_IMPORTS,
            {
              group: ['@/pages', '@/pages/*', '@/app', '@/app/*'],
              message: 'Modules cannot import from `pages/` or `app/`.',
            },
          ],
        },
      ],
    },
  },
  // Module ui/ and pages/ (no radix-ui, no effects, no direct apiClient, no app/ imports)
  {
    files: ['src/modules/*/ui/**/*.{ts,tsx}', 'src/pages/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI, NO_EFFECTS_IN_VIEW, NO_API_CLIENT_IN_VIEW],
          patterns: [
            NO_DEEP_MODULE_IMPORTS,
            { group: ['@/app', '@/app/*'], message: 'Modules and pages cannot import from `app/`.' },
          ],
        },
      ],
    },
  },
  // Module barrels
  {
    files: ['src/modules/*/index.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [
            NO_DEEP_MODULE_IMPORTS,
            {
              group: ['@/pages', '@/pages/*', '@/app', '@/app/*'],
              message: 'Modules cannot import from `pages/` or `app/`.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['scripts/**/*.mjs'],
    extends: [js.configs.recommended],
    languageOptions: {
      ecmaVersion: 2023,
      globals: {
        console: 'readonly',
        process: 'readonly',
        URL: 'readonly',
      },
    },
  },
  eslintConfigPrettier,
);

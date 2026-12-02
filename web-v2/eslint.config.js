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

const NO_COMMON_UI = {
  group: ['@/common/ui', '@/common/ui/*'],
  message: 'Do not import UI primitives into pure/non-UI layers.',
};

const NO_PAGES_OR_APP = {
  group: ['@/pages', '@/pages/*', '@/app', '@/app/*'],
  message: 'Modules cannot import from `pages/` or `app/`.',
};

const NO_APP = {
  group: ['@/app', '@/app/*'],
  message: 'Modules and pages cannot import from `app/`.',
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
  // Global strict confinement: radix-ui is allowed ONLY in src/common/ui/**; cross-module imports must use barrels
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/common/ui/**/*.{ts,tsx}', 'src/**/__tests__/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI],
          patterns: [NO_DEEP_MODULE_IMPORTS],
        },
      ],
    },
  },
  // Pure api/ layer (no React, no UI, no common/i18n/modules/pages/app)
  {
    files: ['src/api/**/*.{ts,tsx}'],
    ignores: ['src/api/__tests__/**', '**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: ['react', 'react-dom', 'radix-ui', '@tanstack/react-query', 'react-router-dom'],
          patterns: [
            {
              group: [
                '@/common',
                '@/common/*',
                '@/common/**',
                '@/i18n',
                '@/i18n/*',
                '@/i18n/**',
                '@/modules/*',
                '@/modules/**',
                '@/pages/*',
                '@/pages/**',
                '@/app',
                '@/app/*',
                '@/app/**',
              ],
              message:
                'Pure `src/api/` layer cannot import upward from app, pages, modules, i18n, or common.',
            },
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
            NO_COMMON_UI,
            {
              group: [
                '@/api',
                '@/api/*',
                '@/i18n',
                '@/i18n/*',
                '@/modules/*',
                '@/pages/*',
                '@/app',
                '@/app/*',
              ],
              message: '`src/common/` must remain domain-agnostic.',
            },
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
            {
              group: [
                '@/api',
                '@/api/*',
                '@/i18n',
                '@/i18n/*',
                '@/modules/*',
                '@/pages/*',
                '@/app',
                '@/app/*',
              ],
              message: '`src/common/ui/` must remain domain-agnostic.',
            },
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
            NO_COMMON_UI,
            {
              group: ['@/api/*', '@/modules/*', '@/pages/*', '@/app', '@/app/*'],
              message: '`src/i18n/` cannot depend on api, modules, pages, or app.',
            },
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
          patterns: [
            {
              group: ['@/api/*', '@/modules/*', '@/pages/*', '@/app', '@/app/*'],
              message: '`LangSwitcher` cannot depend on api, modules, pages, or app.',
            },
          ],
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
          paths: ['react', 'radix-ui', '@tanstack/react-query', 'react-router-dom', NO_API_CLIENT_IN_VIEW],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_COMMON_UI, NO_PAGES_OR_APP],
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
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_COMMON_UI, NO_PAGES_OR_APP],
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
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP],
        },
      ],
    },
  },
  // Module ui/ (no radix-ui, no effects, no direct apiClient, no pages/ or app/ imports)
  {
    files: ['src/modules/*/ui/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI, NO_EFFECTS_IN_VIEW, NO_API_CLIENT_IN_VIEW],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP],
        },
      ],
    },
  },
  // Pages (no radix-ui, no effects, no direct apiClient, no app/ imports)
  {
    files: ['src/pages/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [NO_RADIX_OUTSIDE_UI, NO_EFFECTS_IN_VIEW, NO_API_CLIENT_IN_VIEW],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_APP],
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
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP],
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

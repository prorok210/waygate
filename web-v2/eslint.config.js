import js from '@eslint/js';
import eslintConfigPrettier from 'eslint-config-prettier';
import reactHooks from 'eslint-plugin-react-hooks';
import reactRefresh from 'eslint-plugin-react-refresh';
import tseslint from 'typescript-eslint';

const NO_DEEP_MODULE_IMPORTS = {
  group: ['@/modules/*/*', '@/modules/*/**'],
  message: 'Import from the module public barrel (`@/modules/<name>`), not internal subpaths.',
};

const UI_VENDOR_RESTRICTED_PATHS = [
  {
    name: 'radix-ui',
    message: 'Confine radix-ui imports to `src/common/ui/` primitives.',
  },
  {
    name: '@ui-sdk/core',
    message: 'Confine @ui-sdk imports to `src/common/ui/` primitives.',
  },
  {
    name: '@ui-sdk/react',
    message: 'Confine @ui-sdk imports to `src/common/ui/` primitives.',
  },
  {
    name: 'lucide-react',
    message: 'Confine lucide-react imports to `src/common/ui/` primitives.',
  },
  {
    name: 'recharts',
    message: 'Confine recharts imports to `src/common/ui/` primitives.',
  },
  {
    name: '@tanstack/react-table',
    message: 'Confine @tanstack/react-table imports to `src/common/ui/` primitives.',
  },
];

const UI_VENDOR_RESTRICTED_PATTERNS = [
  {
    group: ['@ui-sdk/*', '@ui-sdk/**'],
    message: 'Confine @ui-sdk/* imports to `src/common/ui/` primitives.',
  },
];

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
      'storybook-static',
      '.verify',
      'public/mockServiceWorker.js',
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
  // Global strict confinement: UI vendor packages are allowed ONLY in src/common/ui/** (and stories/tests); cross-module imports must use barrels
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: [
      'src/common/ui/**/*.{ts,tsx}',
      'src/app/mocks/**/*.{ts,tsx}',
      'src/**/__tests__/**',
      '**/*.test.{ts,tsx}',
      '**/*.stories.{ts,tsx}',
    ],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [NO_DEEP_MODULE_IMPORTS, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Pure api/ layer (no React, no UI, no common/i18n/modules/pages/app)
  {
    files: ['src/api/**/*.{ts,tsx}'],
    ignores: ['src/api/__tests__/**', '**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            'react',
            'react-dom',
            '@tanstack/react-query',
            '@tanstack/react-router',
            ...UI_VENDOR_RESTRICTED_PATHS,
          ],
          patterns: [
            ...UI_VENDOR_RESTRICTED_PATTERNS,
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
  // Domain-agnostic common/ utilities & hooks (no UI vendor libs, no common/ui, no api/i18n/modules/pages/app)
  {
    files: ['src/common/**/*.{ts,tsx}'],
    ignores: [
      'src/common/ui/**/*.{ts,tsx}',
      'src/common/**/__tests__/**',
      '**/*.test.{ts,tsx}',
      '**/*.stories.{ts,tsx}',
    ],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [
            NO_COMMON_UI,
            ...UI_VENDOR_RESTRICTED_PATTERNS,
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
  // Domain-agnostic common/ui/ (ONLY layer allowed to import UI vendor packages; no effects; no api/i18n/modules/pages/app)
  {
    files: ['src/common/ui/**/*.{ts,tsx}'],
    ignores: ['src/common/ui/**/__tests__/**', '**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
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
    ignores: [
      'src/i18n/__tests__/**',
      'src/i18n/LangSwitcher.tsx',
      '**/*.test.{ts,tsx}',
      '**/*.stories.{ts,tsx}',
    ],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [
            NO_COMMON_UI,
            ...UI_VENDOR_RESTRICTED_PATTERNS,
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
          paths: [...UI_VENDOR_RESTRICTED_PATHS, NO_EFFECTS_IN_VIEW],
          patterns: [
            ...UI_VENDOR_RESTRICTED_PATTERNS,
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
    ignores: ['**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [
            'react',
            '@tanstack/react-query',
            '@tanstack/react-router',
            ...UI_VENDOR_RESTRICTED_PATHS,
            NO_API_CLIENT_IN_VIEW,
          ],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_COMMON_UI, NO_PAGES_OR_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Module api/ (no React, no UI, no pages/app)
  {
    files: ['src/modules/*/api/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: ['react', 'react-dom', ...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_COMMON_UI, NO_PAGES_OR_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Module hooks/ (cannot import UI vendor libs, pages/, or app/)
  {
    files: ['src/modules/*/hooks/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Module ui/ (no UI vendor libs, no effects, no direct apiClient, no pages/ or app/ imports)
  {
    files: ['src/modules/*/ui/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS, NO_EFFECTS_IN_VIEW, NO_API_CLIENT_IN_VIEW],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Pages (no UI vendor libs, no effects, no direct apiClient, no app/ imports)
  {
    files: ['src/pages/**/*.{ts,tsx}'],
    ignores: ['**/*.test.{ts,tsx}', '**/*.stories.{ts,tsx}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [...UI_VENDOR_RESTRICTED_PATHS, NO_EFFECTS_IN_VIEW, NO_API_CLIENT_IN_VIEW],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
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
          paths: [...UI_VENDOR_RESTRICTED_PATHS],
          patterns: [NO_DEEP_MODULE_IMPORTS, NO_PAGES_OR_APP, ...UI_VENDOR_RESTRICTED_PATTERNS],
        },
      ],
    },
  },
  // Storybook config, stories, and MSW dev mocks
  {
    files: ['.storybook/**/*.{ts,tsx}', '**/*.stories.{ts,tsx}', 'src/app/mocks/**/*.{ts,tsx}'],
    rules: {
      'react-refresh/only-export-components': 'off',
      'no-restricted-imports': 'off',
    },
  },
  // TypeScript verification scripts (Node runtime)
  {
    files: ['scripts/verify/**/*.ts'],
    languageOptions: {
      ecmaVersion: 2023,
      globals: {
        Buffer: 'readonly',
        URL: 'readonly',
        clearTimeout: 'readonly',
        console: 'readonly',
        fetch: 'readonly',
        process: 'readonly',
        setTimeout: 'readonly',
      },
    },
    rules: {
      'react-refresh/only-export-components': 'off',
      'react-hooks/rules-of-hooks': 'off',
      'react-hooks/exhaustive-deps': 'off',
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

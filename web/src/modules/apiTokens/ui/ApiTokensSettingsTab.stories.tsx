import { http, HttpResponse } from 'msw';
import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_API_TOKENS } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { AuthProvider } from '@/modules/auth';
import { ApiTokensSettingsTab } from './ApiTokensSettingsTab';

const meta = preview.meta({
  title: 'Settings/ApiTokensSettingsTab',
  component: ApiTokensSettingsTab,
  parameters: { useMsw: true },
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
});

export const Populated = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('ci-cluster-sync')).toBeVisible();
    await expect(canvas.getByText('wg_pat_CI01ab…')).toBeVisible();
    await expect(canvas.getByText('Operator')).toBeVisible();
    await expect(canvas.getByText('Viewer')).toBeVisible();
    await expect(canvas.getByText('metrics-scraper')).toBeVisible();
  },
});

export const Empty = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/api-tokens', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('No API tokens issued')).toBeVisible();
  },
});

export const OwnerOnlyGate = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 2, username: 'ops-user', role: 'operator', totp_enabled: false }}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Owner role required')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'API-токены' })).toBeVisible();
    await expect(await canvas.findByText('ci-cluster-sync')).toBeVisible();
  },
});

export const MobileViewport = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/api-tokens', () => HttpResponse.json({ items: MOCK_API_TOKENS })),
      ...handlers,
    );
  },
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('ci-cluster-sync')).toBeVisible();
  },
});

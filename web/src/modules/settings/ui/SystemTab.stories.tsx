import { delay, http, HttpResponse } from 'msw';
import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_SYSTEM_DATABASE } from '@/app/mocks/fixtures';
import { handlers } from '@/app/mocks/handlers';
import { AuthProvider } from '@/modules/auth';
import { SystemTab } from './SystemTab';

const meta = preview.meta({
  title: 'Settings/SystemTab',
  component: SystemTab,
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
    msw.use(
      http.get('/api/v1/system/database', () => HttpResponse.json(MOCK_SYSTEM_DATABASE)),
      ...handlers,
    );
  },
});

export const Healthy = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
    await expect(canvas.getByText(/pg_dump/i)).toBeVisible();
  },
});

export const Degraded = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({
          engine: 'postgresql',
          status: 'degraded',
          server_version: '',
          schema_version: 0,
          pool: {
            acquired_conns: 0,
            idle_conns: 0,
            total_conns: 0,
            max_conns: 25,
          },
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Degraded')).toBeVisible();
    await expect(canvas.getByText(/reported a degraded state/i)).toBeVisible();
    await expect(canvas.getByText('0 / 25')).toBeVisible();
  },
});

export const RequestError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () =>
        HttpResponse.json({ code: 'internal_error', error: 'database status check failed' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(/database status check failed/i)).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Retry' })).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: /База данных PostgreSQL/i })).toBeVisible();
    await expect(await canvas.findByText('17.4')).toBeVisible();
    await expect(canvas.getByText('v1')).toBeVisible();
  },
});

export const Loading = meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', async () => {
        await delay('infinite');
        return HttpResponse.json(MOCK_SYSTEM_DATABASE);
      }),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'PostgreSQL Database' })).toBeVisible();
    await expect(canvas.queryByText('17.4')).not.toBeInTheDocument();
  },
});

export const MobileViewport = meta.story({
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
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.getByText('2 / 25')).toBeVisible();
  },
});

export const DiagnosticsWarnings = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/system/database', () => HttpResponse.json(MOCK_SYSTEM_DATABASE)),
      http.get('/api/v1/system/proxy-check', () =>
        HttpResponse.json({
          status: 'warning',
          detected_client_ip: '198.51.100.42',
          remote_addr: '198.51.100.42',
          trust_proxy_client: false,
          via_trusted_proxy: false,
          trusted_proxies_count: 2,
          direct_tls: false,
          forwarded_proto: 'https',
          forwarded_for_present: true,
          effective_https: false,
          secure_cookies_policy: 'never',
          secure_cookie_resolved: false,
          warnings: ['forwarded_headers_untrusted', 'insecure_transport', 'secure_cookies_never'],
        }),
      ),
      http.get('/api/v1/system/encryption-health', () =>
        HttpResponse.json({
          status: 'warning',
          configured: true,
          active_key_id: 'k2-9f4c1a0b',
          strict_v2: false,
          keyring_key_count: 2,
          legacy_v1_rows: 3,
          legacy_v1_by_column: { 'nodes.reality_private_key_enc': 2, 'providers.config_enc': 1 },
          warnings: ['legacy_v1_present', 'strict_v2_disabled', 'multiple_keyring_keys'],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Proxy & TLS Self-Check' })).toBeVisible();
    await expect(await canvas.findByRole('heading', { name: 'Encryption Health' })).toBeVisible();
    await expect(await canvas.findByText(/nodes\.reality_private_key_enc: 2/i)).toBeVisible();
    await expect(canvas.getByText(/legacy v1 encrypted rows remain/i)).toBeVisible();
  },
});

export const ViewerHidesDiagnostics = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 3, username: 'audit-viewer', role: 'viewer', totp_enabled: false }}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('PostgreSQL')).toBeVisible();
    await expect(canvas.queryByRole('heading', { name: 'Proxy & TLS Self-Check' })).toBeNull();
    await expect(canvas.queryByRole('heading', { name: 'Encryption Health' })).toBeNull();
  },
});

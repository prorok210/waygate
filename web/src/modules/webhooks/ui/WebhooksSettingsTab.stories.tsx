import { HttpResponse, http } from 'msw';
import { expect, userEvent, waitFor, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { resetMockWebhookStore } from '@/app/mocks/webhookStore';
import { AuthProvider } from '@/modules/auth';
import { WebhooksSettingsTab } from './WebhooksSettingsTab';

const meta = preview.meta({
  title: 'Settings/WebhooksSettingsTab',
  component: WebhooksSettingsTab,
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
    resetMockWebhookStore();
    msw.use(...handlers);
  },
});

export const Populated = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('ops-pager')).toBeVisible();
    await expect(canvas.getByText('audit-archive')).toBeVisible();
    await expect(canvas.getByText('HTTP 200')).toBeVisible();
    await expect(canvas.getByText('HTTP 502')).toBeVisible();
  },
});

export const LightTheme = meta.story({
  globals: { theme: 'light' },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('ops-pager')).toBeVisible();
  },
});

export const Empty = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/webhooks', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('No outbound webhooks yet')).toBeVisible();
  },
});

export const Loading = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/webhooks', () => new Promise(() => {})),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Outbound Event Webhooks' })).toBeVisible();
  },
});

export const LongUrlOverflow = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/webhooks', () =>
        HttpResponse.json({
          items: [
            {
              id: 77,
              name: 'enterprise-incident-response-and-observability-webhook-endpoint-primary',
              url: 'https://hooks.example.com/v2/integrations/waygate/clusters/production/eu-central/events/signed/receiver-endpoint',
              events: [
                'node.online',
                'node.offline',
                'alert.fired',
                'alert.resolved',
                'user.created',
                'node.cert_revoked',
              ],
              enabled: true,
              timeout_seconds: 15,
              created_at: '2026-12-23T12:00:00Z',
              updated_at: '2026-12-23T12:00:00Z',
              last_delivery_at: '2026-12-23T12:00:00Z',
              last_status_code: 200,
              last_error: '',
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByText('enterprise-incident-response-and-observability-webhook-endpoint-primary'),
    ).toBeVisible();
  },
});

export const ErrorState = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/webhooks', () =>
        HttpResponse.json({ code: 'internal_error', error: 'Unable to load webhooks' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Unable to load webhooks')).toBeVisible();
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
    await expect(await canvas.findByText('Owner Access Required')).toBeVisible();
  },
});

export const DeliveriesDrawerOpen = meta.story({
  play: async ({ canvas }) => {
    const btn = await canvas.findByRole('button', { name: 'Deliveries for ops-pager' });
    await userEvent.click(btn);
    const body = within(document.body);
    await waitFor(async () => {
      await expect(body.getByRole('heading', { name: 'Delivery History' })).toBeVisible();
      await expect(body.getByText('11111111-1111-4111-8111-111111111101')).toBeVisible();
    });
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('heading', { name: 'Исходящие вебхуки событий' })).toBeVisible();
    await expect(await canvas.findByText('ops-pager')).toBeVisible();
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
    await expect(await canvas.findByText('ops-pager')).toBeVisible();
  },
});

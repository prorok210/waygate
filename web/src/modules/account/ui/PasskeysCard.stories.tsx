import { HttpResponse, delay, http } from 'msw';
import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { handlers } from '@/app/mocks/handlers';
import { AuthProvider } from '@/modules/auth';
import { PasskeysCard } from './PasskeysCard';

const meta = preview.meta({
  title: 'Account/PasskeysCard',
  component: PasskeysCard,
  parameters: { useMsw: true },
  beforeEach({ msw }) {
    msw.use(...handlers);
  },
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialPasskeysEnabled
        initialPasskeysCount={2}
      >
        <Story />
      </AuthProvider>
    ),
  ],
});

export const Default = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Work Laptop (Touch ID)')).toBeVisible();
    await expect(canvas.getByText('YubiKey 5 NFC')).toBeVisible();
    await expect(canvas.getByText('Synced')).toBeVisible();
    await expect(canvas.getByText('Device-bound')).toBeVisible();
  },
});

export const Empty = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('No passkeys registered')).toBeVisible();
  },
});

export const DisabledOnServer = meta.story({
  decorators: [
    (Story) => (
      <AuthProvider
        skipInitialBoot
        initialAdmin={{ id: 1, username: 'admin-ops', role: 'owner', totp_enabled: true }}
        initialPasskeysEnabled={false}
      >
        <Story />
      </AuthProvider>
    ),
  ],
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () => HttpResponse.json({ items: [] })),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(/Passkeys are not configured/i)).toBeVisible();
  },
});

export const SyncEligible = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({
          items: [
            {
              id: 3,
              label: 'Cloud Keychain (Pending Sync)',
              transports: ['internal', 'hybrid'],
              backup_eligible: true,
              backup_state: false,
              aaguid: '00000000-0000-0000-0000-000000000000',
              created_at: '2026-12-20T10:00:00Z',
              last_used_at: null,
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Cloud Keychain (Pending Sync)')).toBeVisible();
    await expect(canvas.getByText('Sync-eligible')).toBeVisible();
  },
});

export const Loading = meta.story({
  parameters: { skipQuerySettle: true },
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', async () => {
        await delay('infinite');
        return HttpResponse.json({ items: [] });
      }),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText('Passkeys (FIDO2 / WebAuthn)')).toBeVisible();
  },
});

export const ApiError = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({ code: 'internal_error', error: 'Database unavailable' }, { status: 500 }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole('button', { name: 'Retry' })).toBeVisible();
  },
});

export const LongLabel = meta.story({
  beforeEach({ msw }) {
    msw.use(
      http.get('/api/v1/auth/passkeys', () =>
        HttpResponse.json({
          items: [
            {
              id: 4,
              label: 'Primary Hardware Security Key For Production Control Plane Cluster',
              transports: ['usb', 'nfc', 'ble'],
              backup_eligible: false,
              backup_state: false,
              aaguid: '00000000-0000-0000-0000-000000000000',
              created_at: '2026-12-20T10:00:00Z',
              last_used_at: '2026-12-22T18:30:00Z',
            },
          ],
        }),
      ),
      ...handlers,
    );
  },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByText('Primary Hardware Security Key For Production Control Plane Cluster'),
    ).toBeVisible();
  },
});

export const Mobile = meta.story({
  globals: {
    viewport: { value: 'mobile', isRotated: false },
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Work Laptop (Touch ID)')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText('Ключи доступа (FIDO2 / WebAuthn)')).toBeVisible();
    await expect(await canvas.findByText('Синхронизируемый')).toBeVisible();
  },
});

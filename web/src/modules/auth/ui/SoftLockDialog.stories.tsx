import { HttpResponse, http } from 'msw';
import { expect, fn, screen, userEvent, waitFor } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { SoftLockDialog } from './SoftLockDialog';

const meta = preview.meta({
  title: 'Auth/SoftLockDialog',
  component: SoftLockDialog,
  parameters: { useMsw: true },
  args: {
    open: true,
    username: 'admin-ops',
    passkeysEnabled: true,
    onUnlock: fn(),
    onSignOut: fn(),
  },
});

export const Default = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(screen.getByText('Session Locked')).toBeVisible();
    await expect(screen.getByRole('button', { name: /Sign Out/i })).toBeVisible();
  },
});

export const WithoutPasskeys = meta.story({
  args: {
    passkeysEnabled: false,
  },
  play: async () => {
    await expect(await screen.findByText('Session Locked')).toBeVisible();
    await expect(screen.queryByRole('button', { name: /Verify with Passkey/i })).toBeNull();
  },
});

export const RateLimited = meta.story({
  args: {
    passkeysEnabled: false,
  },
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/auth/login', () =>
        HttpResponse.json(
          { code: 'rate_limited', error: 'Too many authentication attempts' },
          { status: 429, headers: { 'Retry-After': '45' } },
        ),
      ),
    );
  },
  play: async () => {
    await userEvent.type(await screen.findByLabelText(/Password/i), 'wrong-pass-123');
    await userEvent.click(screen.getByRole('button', { name: 'Unlock Session' }));
    await expect(await screen.findByText(/Too many authentication attempts/i)).toBeVisible();
  },
});

export const TotpStep = meta.story({
  args: {
    passkeysEnabled: false,
  },
  beforeEach({ msw }) {
    msw.use(
      http.post('/api/v1/auth/login', () =>
        HttpResponse.json({
          authenticated: false,
          totp_required: true,
          challenge_token: 'story-chal-1',
        }),
      ),
    );
  },
  play: async () => {
    await userEvent.type(await screen.findByLabelText(/Password/i), 'synthetic-pass-123');
    await userEvent.click(screen.getByRole('button', { name: 'Unlock Session' }));
    await expect(await screen.findByLabelText(/2FA Code or Recovery Code/i)).toBeVisible();
  },
});

export const Mobile = meta.story({
  globals: {
    viewport: { value: 'mobile', isRotated: false },
  },
  play: async () => {
    await expect(await screen.findByText('Session Locked')).toBeVisible();
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
  play: async () => {
    await expect(await screen.findByText('Сессия заблокирована')).toBeVisible();
    await expect(screen.getByRole('button', { name: 'Выйти' })).toBeVisible();
  },
});

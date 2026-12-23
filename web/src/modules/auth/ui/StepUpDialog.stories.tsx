import { expect, fn, screen, waitFor } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { ApiError } from '@/api/client';
import { StepUpDialog } from './StepUpDialog';

const meta = preview.meta({
  title: 'Auth/StepUpDialog',
  component: StepUpDialog,
  args: {
    open: true,
    requiresTotp: false,
    username: 'ops-admin',
    onVerify: fn(async () => ({
      ok: true,
      step_up_expires_at: '2026-12-22T03:30:00Z',
      elevated_until: '2026-12-22T03:30:00Z',
      elevated_seconds_remaining: 600,
    })),
    onSuccess: fn(),
    onCancel: fn(),
  },
});

export const PasswordOnly = meta.story({
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    const passwordInput = screen.getByLabelText(/Current Password/i);
    await userEvent.type(passwordInput, 'ExampleStrongPass!123');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
});

export const WithTwoFactor = meta.story({
  args: {
    requiresTotp: true,
  },
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.type(screen.getByLabelText(/Current Password/i), 'ExampleStrongPass!123');
    await userEvent.type(screen.getByLabelText(/2FA Code or Recovery Code/i), '123456');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
});

export const InvalidPasswordError = meta.story({
  args: {
    onVerify: fn(async () => {
      throw new ApiError({
        status: 400,
        code: 'invalid_credentials',
        error: 'invalid current password',
      });
    }),
  },
  play: async ({ userEvent }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.type(screen.getByLabelText(/Current Password/i), 'wrong-password');
    await userEvent.click(screen.getByRole('button', { name: /Verify & Continue/i }));
    await expect(await screen.findByText(/Invalid current password/i)).toBeVisible();
  },
});

export const WithPasskey = meta.story({
  args: {
    passkeysAvailable: true,
    onPasskeyVerify: fn(async () => ({
      ok: true,
      step_up_expires_at: '2026-12-22T03:30:00Z',
      elevated_until: '2026-12-22T03:30:00Z',
      elevated_seconds_remaining: 600,
    })),
  },
  play: async ({ userEvent, args }) => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
    await userEvent.click(screen.getByRole('button', { name: /Verify with Passkey/i }));
    await waitFor(() => expect(args.onSuccess).toHaveBeenCalledTimes(1));
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    requiresTotp: true,
  },
  play: async () => {
    await expect(await screen.findByText('Подтверждение личности оператора')).toBeVisible();
    await expect(screen.getByText(/Подтверждение действует 10 минут/i)).toBeVisible();
  },
});

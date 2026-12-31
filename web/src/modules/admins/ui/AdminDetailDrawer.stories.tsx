import { expect, fn, screen, waitFor } from 'storybook/test';
import type { Schemas } from '@/api/types';
import preview from '../../../../.storybook/preview';
import { AdminDetailDrawer } from './AdminDetailDrawer';

const SAMPLE_ADMIN: Schemas['AdminDTO'] = {
  id: 1,
  username: 'admin-ops',
  role: 'owner',
  totp_enabled: true,
  created_at: '2026-11-01T08:00:00Z',
  updated_at: '2026-12-01T12:00:00Z',
};

const meta = preview.meta({
  title: 'Admins/AdminDetailDrawer',
  component: AdminDetailDrawer,
  args: {
    admin: SAMPLE_ADMIN,
    isSelf: true,
    onClose: fn(),
    onResetPassword: fn(),
  },
});

export const OwnerSelf = meta.story({
  play: async () => {
    const dialog = await screen.findByRole('dialog');
    await waitFor(() => expect(dialog).toBeVisible());
  },
});

export const OperatorNoTwoFa = meta.story({
  args: {
    admin: {
      ...SAMPLE_ADMIN,
      id: 2,
      username: 'operator-eu',
      role: 'operator',
      totp_enabled: false,
    },
    isSelf: false,
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});

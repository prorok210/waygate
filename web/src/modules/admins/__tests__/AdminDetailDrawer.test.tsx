import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { AdminDetailDrawer } from '../ui/AdminDetailDrawer';

const SAMPLE_ADMIN: Schemas['AdminDTO'] = {
  id: 1,
  username: 'admin-ops',
  role: 'owner',
  totp_enabled: true,
  created_at: '2026-11-01T08:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
};

describe('AdminDetailDrawer', () => {
  it('renders deduplicated role permissions, Metadata section, and triggers Reset Password', async () => {
    const user = createUser();
    const onClose = vi.fn();
    const onResetPassword = vi.fn();

    renderWithProviders(
      <AdminDetailDrawer admin={SAMPLE_ADMIN} isSelf onClose={onClose} onResetPassword={onResetPassword} />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'admin-ops' })).toBeInTheDocument();
    expect(within(dialog).getAllByText('#1')).toHaveLength(1);
    expect(within(dialog).getAllByText('Owner')).toHaveLength(1);
    expect(within(dialog).getByText('2FA Enabled')).toBeInTheDocument();
    expect(within(dialog).getByRole('region', { name: 'Metadata' })).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Reset Password' }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onResetPassword).toHaveBeenCalledWith(SAMPLE_ADMIN);
  });
});

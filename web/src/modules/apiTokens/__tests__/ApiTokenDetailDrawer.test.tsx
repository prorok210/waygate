import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schemas } from '@/api/types';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { ApiTokenDetailDrawer } from '../ui/ApiTokenDetailDrawer';

const ACTIVE_TOKEN: Schemas['APITokenDTO'] = {
  id: 5,
  admin_id: 1,
  name: 'ci-cluster-sync',
  token_prefix: 'wg_pat_CI01ab',
  role: 'operator',
  scopes: ['read:nodes', 'cluster:apply'],
  allowed_cidrs: ['198.51.100.0/24'],
  created_at: '2026-11-20T10:00:00Z',
  last_used_at: '2026-12-02T14:40:00Z',
  expires_at: '2027-02-20T10:00:00Z',
  revoked_at: null,
};

describe('ApiTokenDetailDrawer', () => {
  it('renders deduplicated prefix, scopes, CIDRs, and danger-outline Revoke action for active tokens', async () => {
    const user = createUser();
    const onClose = vi.fn();
    const onRevoke = vi.fn();

    renderWithProviders(<ApiTokenDetailDrawer token={ACTIVE_TOKEN} onClose={onClose} onRevoke={onRevoke} />);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: 'ci-cluster-sync' })).toBeInTheDocument();
    expect(within(dialog).getAllByText('wg_pat_CI01ab…')).toHaveLength(1);
    expect(within(dialog).getByText('read:nodes')).toBeInTheDocument();
    expect(within(dialog).getByText('198.51.100.0/24')).toBeInTheDocument();

    const revokeBtn = within(dialog).getByRole('button', { name: 'Revoke' });
    expect(revokeBtn).toHaveAttribute('data-variant', 'danger-outline');
    await user.click(revokeBtn);
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(onRevoke).toHaveBeenCalledWith(ACTIVE_TOKEN);
  });

  it('hides Revoke button when token is already revoked', async () => {
    renderWithProviders(
      <ApiTokenDetailDrawer
        token={{ ...ACTIVE_TOKEN, revoked_at: '2026-12-02T15:00:00Z', allowed_cidrs: [] }}
        onClose={vi.fn()}
        onRevoke={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByRole('button', { name: 'Revoke' })).not.toBeInTheDocument();
    expect(within(dialog).getByText('Any IP')).toBeInTheDocument();
  });
});

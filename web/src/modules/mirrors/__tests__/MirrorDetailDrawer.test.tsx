import { screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MOCK_MIRRORS } from '@/app/mocks/fixturesMirrors';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { MirrorDetailDrawer } from '../ui/MirrorDetailDrawer';

describe('MirrorDetailDrawer', () => {
  it('renders deduplicated endpoint, TLS/DNS details, Renew TLS for ACME, and operational callbacks', async () => {
    const user = createUser();
    const onCheck = vi.fn();
    const onRenew = vi.fn();
    const onToggleEnabled = vi.fn();
    const onEdit = vi.fn();

    const acmeMirror = MOCK_MIRRORS[1]!; // backup-fi.example.com (acme_dns01, degraded)
    renderWithProviders(
      <MirrorDetailDrawer
        mirror={acmeMirror}
        canMutate
        onClose={vi.fn()}
        onCheck={onCheck}
        onRenew={onRenew}
        onToggleEnabled={onToggleEnabled}
        onEdit={onEdit}
      />,
      { routes: [{ path: '/nodes/$id', element: <div>Node detail</div> }] },
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('heading', { name: acmeMirror.domain })).toBeInTheDocument();
    expect(within(dialog).getByText(acmeMirror.url)).toBeInTheDocument();
    const nodeLink = within(dialog).getByRole('link', { name: /standby-fi-04/i });
    expect(nodeLink).toHaveAttribute('href', `/nodes/${acmeMirror.node_id}`);
    expect(dialog.querySelector('svg.lucide-arrow-up-right')).toBeNull();

    await user.click(within(dialog).getByRole('button', { name: 'Check' }));
    expect(onCheck).toHaveBeenCalledWith(acmeMirror);

    await user.click(within(dialog).getByRole('button', { name: 'Renew TLS' }));
    expect(onRenew).toHaveBeenCalledWith(acmeMirror);

    await user.click(within(dialog).getByRole('button', { name: 'Disable' }));
    expect(onToggleEnabled).toHaveBeenCalledWith(acmeMirror, false);

    await user.click(within(dialog).getByTestId('mirror-detail-edit-button'));
    expect(onEdit).toHaveBeenCalledWith(acmeMirror);
  });

  it('hides mutation actions in viewer read-only mode', async () => {
    renderWithProviders(
      <MirrorDetailDrawer
        mirror={MOCK_MIRRORS[0]!}
        canMutate={false}
        onClose={vi.fn()}
        onCheck={vi.fn()}
        onRenew={vi.fn()}
        onToggleEnabled={vi.fn()}
        onEdit={vi.fn()}
      />,
    );

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByTestId('mirror-detail-edit-button')).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Check' })).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('button', { name: 'Renew TLS' })).not.toBeInTheDocument();
  });
});

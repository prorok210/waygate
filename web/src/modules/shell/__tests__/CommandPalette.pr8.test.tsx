import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import { CommandPalette } from '../ui/CommandPalette';

describe('CommandPalette PR-8 enhancements', () => {
  it('calls scrollIntoView when navigating options with ArrowDown and ArrowUp', async () => {
    const user = userEvent.setup({ delay: null });
    const scrollSpy = vi.fn();
    const original = HTMLElement.prototype.scrollIntoView;
    HTMLElement.prototype.scrollIntoView = scrollSpy;

    try {
      renderWithProviders(<CommandPalette open onOpenChange={vi.fn()} adminRole="owner" entities={[]} />);

      const combo = screen.getByRole('combobox');
      await user.click(combo);
      await user.keyboard('{ArrowDown}');
      expect(scrollSpy).toHaveBeenCalledWith({ block: 'nearest' });

      scrollSpy.mockClear();
      await user.keyboard('{ArrowUp}');
      expect(scrollSpy).toHaveBeenCalledWith({ block: 'nearest' });
    } finally {
      HTMLElement.prototype.scrollIntoView = original;
    }
  });

  it('exposes quick actions including Apply Pending Changes for operators/owners and hides them for viewers', () => {
    const onApply = vi.fn();
    const { unmount } = renderWithProviders(
      <CommandPalette
        open
        onOpenChange={vi.fn()}
        adminRole="operator"
        entities={[]}
        pendingChangesCount={3}
        onApplyPendingChanges={onApply}
      />,
    );

    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByRole('option', { name: /Apply Pending Changes/i })).toBeInTheDocument();
    expect(within(dialog).getByRole('option', { name: /Add User/i })).toBeInTheDocument();
    expect(within(dialog).getByRole('option', { name: /Add Subscription/i })).toBeInTheDocument();
    expect(within(dialog).getByRole('option', { name: /Add Gateway/i })).toBeInTheDocument();
    expect(within(dialog).getByRole('option', { name: /Add Mirror/i })).toBeInTheDocument();
    unmount();

    renderWithProviders(
      <CommandPalette
        open
        onOpenChange={vi.fn()}
        adminRole="viewer"
        entities={[]}
        pendingChangesCount={3}
        onApplyPendingChanges={onApply}
      />,
    );

    const viewerDialog = screen.getByRole('dialog');
    expect(
      within(viewerDialog).queryByRole('option', { name: /Apply Pending Changes/i }),
    ).not.toBeInTheDocument();
    expect(within(viewerDialog).queryByRole('option', { name: /Add User/i })).not.toBeInTheDocument();
    expect(within(viewerDialog).queryByRole('option', { name: /Add Subscription/i })).not.toBeInTheDocument();
    expect(within(viewerDialog).queryByRole('option', { name: /Add Gateway/i })).not.toBeInTheDocument();
    expect(within(viewerDialog).queryByRole('option', { name: /Add Mirror/i })).not.toBeInTheDocument();
  });
});

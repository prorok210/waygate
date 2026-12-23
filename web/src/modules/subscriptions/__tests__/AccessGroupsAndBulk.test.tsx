import { screen, waitFor, within } from '@testing-library/react';
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import {
  MOCK_ACCESS_GROUPS,
  MOCK_CHAINS,
  MOCK_SUBSCRIPTIONS,
  MOCK_SUBSCRIPTION_DEVICES,
} from '@/app/mocks/fixtures';
import { resetMockPR11Store } from '@/app/mocks/handlersPR11';
import { server } from '@/app/mocks/node';
import { createUser, renderWithProviders } from '@/test/testUtils';
import { AccessGroupsTab } from '../ui/AccessGroupsTab';
import { SubscriptionDevicesSection } from '../ui/SubscriptionDevicesSection';
import { SubscriptionMobileCard } from '../ui/SubscriptionMobileCard';
import { SubscriptionsBulkBar } from '../ui/SubscriptionsBulkBar';

beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => {
  server.resetHandlers();
  resetMockPR11Store();
});
afterAll(() => server.close());

describe('PR-11 subscriptions UI components', () => {
  it('renders AccessGroupsTab cards and triggers edit/delete callbacks for operators', async () => {
    const user = createUser();
    const onOpenEdit = vi.fn();
    const onRequestDelete = vi.fn();

    renderWithProviders(
      <AccessGroupsTab
        groups={MOCK_ACCESS_GROUPS}
        chains={MOCK_CHAINS}
        isLoading={false}
        errorMessage={null}
        canMutate
        formState={{ open: false, mode: 'create', group: null }}
        deleteTarget={null}
        saving={false}
        deleting={false}
        onRetry={vi.fn()}
        onOpenCreate={vi.fn()}
        onOpenEdit={onOpenEdit}
        onCloseForm={vi.fn()}
        onCreate={vi.fn(async () => undefined)}
        onUpdate={vi.fn(async () => undefined)}
        onRequestDelete={onRequestDelete}
        onCancelDelete={vi.fn()}
        onConfirmDelete={vi.fn(async () => undefined)}
      />,
    );

    const firstGroup = MOCK_ACCESS_GROUPS[0]!;
    expect(screen.getByText(firstGroup.name)).toBeInTheDocument();
    await user.click(screen.getAllByRole('button', { name: 'Edit' })[0]!);
    expect(onOpenEdit).toHaveBeenCalledWith(firstGroup);
    await user.click(screen.getAllByRole('button', { name: 'Delete' })[0]!);
    expect(onRequestDelete).toHaveBeenCalledWith(firstGroup);
  });

  it('hides AccessGroupsTab mutate actions in viewer read-only mode', () => {
    renderWithProviders(
      <AccessGroupsTab
        groups={MOCK_ACCESS_GROUPS}
        chains={MOCK_CHAINS}
        isLoading={false}
        errorMessage={null}
        canMutate={false}
        formState={{ open: false, mode: 'create', group: null }}
        deleteTarget={null}
        saving={false}
        deleting={false}
        onRetry={vi.fn()}
        onOpenCreate={vi.fn()}
        onOpenEdit={vi.fn()}
        onCloseForm={vi.fn()}
        onCreate={vi.fn(async () => undefined)}
        onUpdate={vi.fn(async () => undefined)}
        onRequestDelete={vi.fn()}
        onCancelDelete={vi.fn()}
        onConfirmDelete={vi.fn(async () => undefined)}
      />,
    );

    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('submits assign_access_group and reset_traffic actions from SubscriptionsBulkBar', async () => {
    const user = createUser();
    const onClear = vi.fn();
    const onApply = vi.fn(async () => undefined);

    renderWithProviders(
      <SubscriptionsBulkBar
        selectedCount={3}
        accessGroups={MOCK_ACCESS_GROUPS}
        chains={MOCK_CHAINS}
        isPending={false}
        onClear={onClear}
        onApply={onApply}
      />,
    );

    expect(screen.getByText(/3 selected/i)).toBeInTheDocument();

    const firstGroup = MOCK_ACCESS_GROUPS[0]!;
    await user.click(screen.getByRole('button', { name: 'Assign Group' }));
    const groupDialog = await screen.findByRole('dialog');
    await user.click(within(groupDialog).getByRole('combobox'));
    await user.click(await screen.findByRole('option', { name: firstGroup.name }));
    await user.click(within(groupDialog).getByRole('button', { name: 'Apply' }));
    await waitFor(() => {
      expect(onApply).toHaveBeenCalledWith({
        action: 'assign_access_group',
        access_group_id: firstGroup.id,
      });
    });

    await user.click(screen.getByRole('button', { name: 'Reset Traffic' }));
    const resetDialog = await screen.findByRole('alertdialog');
    await user.click(within(resetDialog).getByRole('button', { name: 'Reset Traffic' }));
    await waitFor(() => {
      expect(onApply).toHaveBeenCalledWith({ action: 'reset_traffic' });
    });

    await user.click(screen.getByRole('button', { name: 'Clear' }));
    expect(onClear).toHaveBeenCalledTimes(1);
  });

  it('loads bound HWID prefixes via API and revokes a device after confirmation', async () => {
    const user = createUser();
    const devices = MOCK_SUBSCRIPTION_DEVICES[1] ?? [];
    expect(devices.length).toBeGreaterThan(0);

    renderWithProviders(<SubscriptionDevicesSection subscriptionId={1} open canMutate />);

    const firstDevice = devices[0]!;
    expect(await screen.findByText(new RegExp(firstDevice.hwid_prefix))).toBeInTheDocument();

    await user.click(screen.getAllByRole('button', { name: 'Revoke' })[0]!);
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Revoke' }));

    await waitFor(() => {
      expect(screen.queryByText(new RegExp(firstDevice.hwid_prefix))).not.toBeInTheDocument();
    });
  });

  it('renders access_group_name and a 40px touch-target checkbox on SubscriptionMobileCard', async () => {
    const user = createUser();
    const onToggleSelect = vi.fn();
    const onCardClick = vi.fn();
    const sub = {
      ...MOCK_SUBSCRIPTIONS[0]!,
      access_group_id: MOCK_ACCESS_GROUPS[0]!.id,
      access_group_name: MOCK_ACCESS_GROUPS[0]!.name,
    };

    renderWithProviders(
      <div onClick={onCardClick}>
        <SubscriptionMobileCard
          sub={sub}
          isSelected={false}
          resetting={false}
          canMutate
          checked={false}
          onToggleSelect={onToggleSelect}
          onOpenDelivery={vi.fn()}
          onResetTraffic={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
      </div>,
    );

    expect(screen.getByText(sub.access_group_name)).toBeInTheDocument();
    const checkbox = screen.getByRole('checkbox', { name: `Select subscription ${sub.name}` });
    const wrapper = checkbox.closest('label');
    expect(wrapper).not.toBeNull();
    expect(wrapper).toHaveClass('waygate-touch-target', 'min-h-10', 'min-w-10');

    await user.click(wrapper!);
    expect(onToggleSelect).toHaveBeenCalledWith(sub.id);
    expect(onCardClick).not.toHaveBeenCalled();
  });
});

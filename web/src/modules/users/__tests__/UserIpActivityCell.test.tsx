import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import type { UserIpActivityEntry } from '../model/ipActivity';
import { UserIpActivityCell } from '../ui/UserIpActivityCell';

const multiEntries: UserIpActivityEntry[] = [
  {
    ip: '192.0.2.84',
    subscriptionId: 101,
    subscriptionName: 'alice-laptop',
    subscriptionStatus: 'active',
  },
  {
    ip: '198.51.100.12',
    subscriptionId: 102,
    subscriptionName: 'alice-phone',
    subscriptionStatus: 'limited',
  },
  {
    ip: '203.0.113.55',
    subscriptionId: null,
    subscriptionName: null,
    subscriptionStatus: null,
  },
];

describe('UserIpActivityCell', () => {
  it('renders Offline muted state when entries list is empty', () => {
    renderWithProviders(<UserIpActivityCell entries={[]} />);
    expect(screen.getByText('Offline')).toBeInTheDocument();
    expect(screen.queryByTestId('user-ip-activity-trigger')).not.toBeInTheDocument();
  });

  it('renders compact single IP without subscription suffix and opens HoverPopover on hover and keyboard', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<UserIpActivityCell entries={[multiEntries[0]!]} />);

    const primary = screen.getByTestId('user-ip-activity-primary');
    expect(primary).toHaveTextContent('192.0.2.84');
    expect(primary).not.toHaveTextContent('alice-laptop');
    expect(screen.queryByTestId('user-ip-activity-more')).not.toBeInTheDocument();

    const trigger = screen.getByTestId('user-ip-activity-trigger');
    expect(trigger).not.toHaveAttribute('title');

    await user.hover(trigger);
    const popover = await screen.findByTestId('user-ip-activity-popover');
    expect(popover).toBeVisible();
    expect(within(popover).getByText('192.0.2.84')).toBeInTheDocument();
    expect(within(popover).getByText('alice-laptop')).toBeInTheDocument();
    expect(within(popover).getByText('Active')).toBeInTheDocument();

    await user.unhover(trigger);
    await waitFor(() => {
      expect(screen.queryByTestId('user-ip-activity-popover')).not.toBeInTheDocument();
    });

    trigger.focus();
    await user.keyboard('{Enter}');
    const keyboardPopover = await screen.findByTestId('user-ip-activity-popover');
    expect(keyboardPopover).toBeVisible();

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByTestId('user-ip-activity-popover')).not.toBeInTheDocument();
    });
  });

  it('renders +N more pill for multiple IPs and lists every entry with subscription and status in popover', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<UserIpActivityCell entries={multiEntries} />);

    expect(screen.getByTestId('user-ip-activity-primary')).toHaveTextContent('192.0.2.84');
    const morePill = screen.getByTestId('user-ip-activity-more');
    expect(morePill).toHaveTextContent('+2 more');
    expect(morePill).not.toHaveAttribute('title');

    await user.click(screen.getByTestId('user-ip-activity-trigger'));
    const popover = await screen.findByTestId('user-ip-activity-popover');
    const items = within(popover).getAllByTestId('user-ip-activity-popover-item');
    expect(items).toHaveLength(3);

    expect(items[0]).toHaveTextContent('192.0.2.84');
    expect(items[0]).toHaveTextContent('alice-laptop');
    expect(items[0]).toHaveTextContent('Active');

    expect(items[1]).toHaveTextContent('198.51.100.12');
    expect(items[1]).toHaveTextContent('alice-phone');
    expect(items[1]).toHaveTextContent('Limited');

    expect(items[2]).toHaveTextContent('203.0.113.55');
    expect(items[2]).toHaveTextContent('Unattributed subscription');
  });
});

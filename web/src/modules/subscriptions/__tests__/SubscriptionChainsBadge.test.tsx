import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { SubscriptionChainDTO } from '@/api/types';
import { renderWithProviders } from '@/test/testUtils';
import { SubscriptionChainsBadge } from '../ui/SubscriptionChainsBadge';

const sampleChains: SubscriptionChainDTO[] = [
  {
    chain_id: 7,
    chain_name: 'eu-xhttp-relay',
    chain_label: 'EU Relay',
    client_uuid: '11111111-2222-4333-8444-555555555555',
  },
  {
    chain_id: 12,
    chain_name: 'us-vision-exit',
    chain_label: 'US Exit',
    client_uuid: 'abcdef12-3456-4789-8abc-def012345678',
  },
  {
    chain_id: 19,
    chain_name: 'sg-low-latency',
    chain_label: 'SG Edge',
    client_uuid: '99999999-aaaa-4bbb-8ccc-dddddddddddd',
  },
  {
    chain_id: 24,
    chain_name: 'jp-backup-grpc',
    chain_label: 'JP Backup',
    client_uuid: '88888888-bbbb-4ccc-8ddd-eeeeeeeeeeee',
  },
];

describe('SubscriptionChainsBadge', () => {
  it('renders a plain muted pill without a hover trigger when chains is empty', () => {
    renderWithProviders(<SubscriptionChainsBadge chains={[]} />);

    const emptyPill = screen.getByTestId('subscription-chains-empty');
    expect(emptyPill).toHaveTextContent('0 chains');
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
  });

  it('renders up to maxVisible chain names directly as /chains/:id links without UUIDs or overflow trigger', () => {
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains.slice(0, 2)} />);

    const firstLink = screen.getByRole('link', { name: 'eu-xhttp-relay' });
    expect(firstLink).toHaveAttribute('href', '/chains/7');

    const secondLink = screen.getByRole('link', { name: 'us-vision-exit' });
    expect(secondLink).toHaveAttribute('href', '/chains/12');

    expect(screen.queryByTestId('subscription-chains-trigger')).not.toBeInTheDocument();
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    expect(screen.queryByText(/11111111/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/abcdef12/i)).not.toBeInTheDocument();
  });

  it('shows first maxVisible chain names and opens popover on hover over +N more showing remaining chains without UUIDs', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />);

    expect(screen.getByRole('link', { name: 'eu-xhttp-relay' })).toHaveAttribute('href', '/chains/7');
    expect(screen.getByRole('link', { name: 'us-vision-exit' })).toHaveAttribute('href', '/chains/12');
    expect(screen.queryByRole('link', { name: 'sg-low-latency' })).not.toBeInTheDocument();

    const trigger = screen.getByTestId('subscription-chains-trigger');
    expect(trigger).toHaveTextContent('+2 more');
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger.className).toContain('waygate-touch-target');
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();

    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(popover.className).toContain('z-[60]');
    expect(within(popover).getByText('More Chains')).toBeInTheDocument();
    expect(within(popover).getByText('2')).toBeInTheDocument();

    const thirdLink = within(popover).getByRole('link', { name: 'sg-low-latency' });
    expect(thirdLink).toHaveAttribute('href', '/chains/19');
    expect(thirdLink).not.toHaveAttribute('tabindex', '-1');

    const fourthLink = within(popover).getByRole('link', { name: 'jp-backup-grpc' });
    expect(fourthLink).toHaveAttribute('href', '/chains/24');
    expect(fourthLink).not.toHaveAttribute('tabindex', '-1');

    expect(within(popover).queryByRole('link', { name: 'eu-xhttp-relay' })).not.toBeInTheDocument();
    expect(popover.textContent).not.toContain('99999999');
    expect(popover.textContent).not.toContain('88888888');

    // Moving cursor into popover content keeps it open; leaving closes after closeDelay
    await user.hover(popover);
    expect(screen.getByTestId('subscription-chains-popover')).toBeInTheDocument();

    await user.unhover(popover);
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
  });

  it('toggles popover on click/tap without bubbling to parent row click and stops propagation on direct chain links', async () => {
    const user = userEvent.setup({ delay: null });
    const onParentClick = vi.fn();

    renderWithProviders(
      <div onClick={onParentClick}>
        <SubscriptionChainsBadge chains={sampleChains} />
      </div>,
    );

    const directLink = screen.getByRole('link', { name: 'eu-xhttp-relay' });
    await user.click(directLink);
    expect(onParentClick).not.toHaveBeenCalled();

    const trigger = screen.getByTestId('subscription-chains-trigger');
    expect(trigger).toHaveAttribute('aria-expanded', 'false');

    await user.click(trigger);
    expect(onParentClick).not.toHaveBeenCalled();
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(await screen.findByTestId('subscription-chains-popover')).toBeInTheDocument();

    await user.click(trigger);
    expect(onParentClick).not.toHaveBeenCalled();
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
  });

  it('opens on keyboard Enter, allows Tab focus onto every hidden chain link, and restores trigger focus on Escape', async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />);

    const trigger = screen.getByTestId('subscription-chains-trigger');
    trigger.focus();
    expect(trigger).toHaveFocus();
    expect(trigger).toHaveAttribute('aria-expanded', 'false');

    await user.keyboard('{Enter}');
    expect(trigger).toHaveAttribute('aria-expanded', 'true');

    const popover = await screen.findByTestId('subscription-chains-popover');
    const firstHiddenLink = within(popover).getByRole('link', { name: 'sg-low-latency' });
    const secondHiddenLink = within(popover).getByRole('link', { name: 'jp-backup-grpc' });

    expect(popover).toHaveFocus();
    expect(firstHiddenLink).not.toHaveAttribute('tabindex', '-1');
    expect(secondHiddenLink).not.toHaveAttribute('tabindex', '-1');

    await user.tab();
    expect(firstHiddenLink).toHaveFocus();
    await user.tab();
    expect(secondHiddenLink).toHaveFocus();

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger).toHaveFocus();
  });

  it('localizes 0-chain pill, +more trigger, and popover heading in Russian', async () => {
    const user = userEvent.setup({ delay: null });
    const { unmount } = renderWithProviders(<SubscriptionChainsBadge chains={[]} />, { lang: 'ru' });
    expect(screen.getByTestId('subscription-chains-empty')).toHaveTextContent('0 цепочек');
    unmount();

    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />, { lang: 'ru' });
    const trigger = screen.getByTestId('subscription-chains-trigger');
    expect(trigger).toHaveTextContent('+ещё 2');
    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(within(popover).getByText('Ещё цепочки')).toBeInTheDocument();
  });
});

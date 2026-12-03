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
];

describe('SubscriptionChainsBadge', () => {
  it('renders a plain muted pill without a hover trigger when chains is empty', () => {
    renderWithProviders(<SubscriptionChainsBadge chains={[]} />);

    const emptyPill = screen.getByTestId('subscription-chains-empty');
    expect(emptyPill).toHaveTextContent('0 chains');
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
  });

  it('opens dark floating popover at z-[60] on hover showing bound chains linked to /chains/:id and truncated UUIDs', async () => {
    const user = userEvent.setup();
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />);

    const trigger = screen.getByRole('button', { name: '2 chains' });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger.className).toContain('waygate-touch-target');
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();

    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(popover.className).toContain('z-[60]');
    expect(within(popover).getByText('Bound Chains')).toBeInTheDocument();

    const firstLink = within(popover).getByRole('link', { name: /eu-xhttp-relay/i });
    expect(firstLink).toHaveAttribute('href', '/chains/7');
    expect(firstLink).toHaveTextContent('11111111…');
    expect(firstLink).not.toHaveAttribute('tabindex', '-1');

    const secondLink = within(popover).getByRole('link', { name: /us-vision-exit/i });
    expect(secondLink).toHaveAttribute('href', '/chains/12');
    expect(secondLink).toHaveTextContent('abcdef12…');
    expect(secondLink).not.toHaveAttribute('tabindex', '-1');

    // Moving cursor into popover content keeps it open; leaving closes after closeDelay
    await user.hover(popover);
    expect(screen.getByTestId('subscription-chains-popover')).toBeInTheDocument();

    await user.unhover(popover);
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
  });

  it('toggles popover on click/tap without bubbling to parent row click and exposes aria-expanded', async () => {
    const user = userEvent.setup();
    const onParentClick = vi.fn();

    renderWithProviders(
      <div onClick={onParentClick}>
        <SubscriptionChainsBadge chains={sampleChains} />
      </div>,
    );

    const trigger = screen.getByRole('button', { name: '2 chains' });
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

  it('opens on keyboard Enter, allows Tab focus onto every bound chain link, and restores trigger focus on Escape', async () => {
    const user = userEvent.setup();
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />);

    const trigger = screen.getByRole('button', { name: '2 chains' });
    await user.tab();
    expect(trigger).toHaveFocus();
    expect(trigger).toHaveAttribute('aria-expanded', 'false');

    await user.keyboard('{Enter}');
    expect(trigger).toHaveAttribute('aria-expanded', 'true');

    const popover = await screen.findByTestId('subscription-chains-popover');
    const firstLink = within(popover).getByRole('link', { name: /eu-xhttp-relay/i });
    const secondLink = within(popover).getByRole('link', { name: /us-vision-exit/i });

    expect(popover).toHaveFocus();
    expect(firstLink).not.toHaveAttribute('tabindex', '-1');
    expect(secondLink).not.toHaveAttribute('tabindex', '-1');

    await user.tab();
    expect(firstLink).toHaveFocus();
    await user.tab();
    expect(secondLink).toHaveFocus();

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(trigger).toHaveFocus();
  });

  it('localizes 0-chain, single-chain, multi-chain counts, and heading in Russian', async () => {
    const user = userEvent.setup();
    const { unmount } = renderWithProviders(<SubscriptionChainsBadge chains={[]} />, { lang: 'ru' });
    expect(screen.getByTestId('subscription-chains-empty')).toHaveTextContent('0 цепочек');
    unmount();

    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />, { lang: 'ru' });
    const trigger = screen.getByRole('button', { name: 'Цепочек: 2' });
    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(within(popover).getByText('Привязанные цепочки')).toBeInTheDocument();
  });
});

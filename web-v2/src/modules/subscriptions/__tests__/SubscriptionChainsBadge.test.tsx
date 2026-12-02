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

  it('opens dark floating popover on hover showing bound chains linked to /chains/:id and truncated UUIDs', async () => {
    const user = userEvent.setup();
    renderWithProviders(<SubscriptionChainsBadge chains={sampleChains} />);

    const trigger = screen.getByRole('button', { name: '2 chains' });
    expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();

    await user.hover(trigger);

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(within(popover).getByText('Bound Chains')).toBeInTheDocument();

    const firstLink = within(popover).getByRole('link', { name: /eu-xhttp-relay/i });
    expect(firstLink).toHaveAttribute('href', '/chains/7');
    expect(firstLink).toHaveTextContent('11111111…');

    const secondLink = within(popover).getByRole('link', { name: /us-vision-exit/i });
    expect(secondLink).toHaveAttribute('href', '/chains/12');
    expect(secondLink).toHaveTextContent('abcdef12…');

    await user.unhover(trigger);
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
  });

  it('opens popover on keyboard focus and stops propagation when trigger is clicked', async () => {
    const user = userEvent.setup();
    const onParentClick = vi.fn();

    renderWithProviders(
      <div onClick={onParentClick}>
        <SubscriptionChainsBadge chains={[sampleChains[0]!]} />
      </div>,
    );

    const trigger = screen.getByRole('button', { name: '1 chain' });
    await user.tab();
    expect(trigger).toHaveFocus();

    const popover = await screen.findByTestId('subscription-chains-popover');
    expect(within(popover).getByRole('link', { name: /eu-xhttp-relay/i })).toHaveAttribute(
      'href',
      '/chains/7',
    );

    await user.click(trigger);
    expect(onParentClick).not.toHaveBeenCalled();

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByTestId('subscription-chains-popover')).not.toBeInTheDocument();
    });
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

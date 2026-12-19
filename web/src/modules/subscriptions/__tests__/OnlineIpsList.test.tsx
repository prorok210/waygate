import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { renderWithProviders } from '@/test/testUtils';
import { OnlineIpsList } from '../ui/OnlineIpsList';

describe('OnlineIpsList', () => {
  it('renders offline label when no IPs are connected', () => {
    renderWithProviders(<OnlineIpsList ips={[]} />);
    expect(screen.getByText('Offline')).toBeInTheDocument();
    expect(screen.queryByTestId('online-ips-list')).not.toBeInTheDocument();
  });

  it('stacks up to maxVisible IPs in a vertical column without overflow popover', () => {
    renderWithProviders(<OnlineIpsList ips={['192.0.2.10', '198.51.100.20', '203.0.113.30']} />);

    const list = screen.getByTestId('online-ips-list');
    expect(list.className).toContain('flex-col');
    expect(
      within(list)
        .getAllByTestId('online-ip-chip')
        .map((el) => el.textContent),
    ).toEqual(['192.0.2.10', '198.51.100.20', '203.0.113.30']);
    expect(screen.queryByTestId('online-ips-overflow')).not.toBeInTheDocument();
    expect(screen.queryByTestId('online-ips-trigger')).not.toBeInTheDocument();
  });

  it('hides extra IPs behind +N badge and reveals all IPs in HoverPopover on hover and keyboard without propagating row click', async () => {
    const user = userEvent.setup({ delay: null });
    const onParentClick = vi.fn();
    const ips = ['192.0.2.10', '198.51.100.20', '203.0.113.30', '2001:db8::40', '203.0.113.99'];

    renderWithProviders(
      <div onClick={onParentClick}>
        <OnlineIpsList ips={ips} />
      </div>,
    );

    expect(screen.getAllByTestId('online-ip-chip')).toHaveLength(3);
    const overflow = screen.getByTestId('online-ips-overflow');
    expect(overflow).toHaveTextContent('+2');
    expect(overflow).not.toHaveAttribute('title');

    const trigger = screen.getByTestId('online-ips-trigger');
    await user.hover(trigger);
    const popover = await screen.findByTestId('online-ips-popover');
    expect(
      within(popover)
        .getAllByTestId('online-ips-popover-item')
        .map((el) => el.textContent),
    ).toEqual(ips);

    await user.keyboard('{Escape}');
    expect(screen.queryByTestId('online-ips-popover')).not.toBeInTheDocument();

    trigger.focus();
    await user.keyboard('{Enter}');
    expect(await screen.findByTestId('online-ips-popover')).toBeInTheDocument();

    await user.click(trigger);
    expect(onParentClick).not.toHaveBeenCalled();
  });
});

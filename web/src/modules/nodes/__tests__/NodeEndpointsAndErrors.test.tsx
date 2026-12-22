import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { NodeEndpointsCell } from '../ui/NodeEndpointsCell';
import { NodeErrorPopover } from '../ui/NodeErrorPopover';
import { NodeMobileCard } from '../ui/NodeMobileCard';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

describe('NodeEndpointsCell', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders IPv4, IPv6, and DNS as stacked copyable buttons without mTLS clutter and stops row click propagation', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);

    const onRowClick = vi.fn();
    const node = makeNode({
      id: 7,
      public_ipv4: '198.51.100.42',
      public_ipv6: '2001:db8::42',
      public_domain: 'edge-42.example.com',
      agent_addr: '10.250.0.42:9223',
    });

    const { wrapper } = renderWithProviders(
      <div onClick={onRowClick}>
        <NodeEndpointsCell node={node} />
      </div>,
    );
    render(wrapper);

    expect(screen.queryByText(/mTLS/i)).not.toBeInTheDocument();
    expect(screen.queryByText('10.250.0.42:9223')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Copy 198.51.100.42' }));
    await user.click(screen.getByTestId('node-endpoint-ipv6-7'));
    await user.click(screen.getByTestId('node-endpoint-domain-7'));

    expect(writeText).toHaveBeenNthCalledWith(1, '198.51.100.42');
    expect(writeText).toHaveBeenNthCalledWith(2, '2001:db8::42');
    expect(writeText).toHaveBeenNthCalledWith(3, 'edge-42.example.com');
    expect(onRowClick).not.toHaveBeenCalled();
  });

  it('shows em-dash when public IPv4 is absent while keeping DNS copyable', () => {
    const node = makeNode({
      id: 8,
      public_ipv4: '',
      public_ipv6: '',
      public_domain: 'ipv6-free.example.com',
    });

    const { wrapper } = renderWithProviders(<NodeEndpointsCell node={node} />);
    render(wrapper);

    expect(screen.getByText('—')).toBeInTheDocument();
    expect(screen.getByTestId('node-endpoint-domain-8')).toHaveTextContent('ipv6-free.example.com');
  });

  it('renders non-interactive text on mobile so card taps propagate to row navigation', async () => {
    const user = userEvent.setup({ delay: null });
    const onCardClick = vi.fn();
    const node = makeNode({
      id: 9,
      public_ipv4: '198.51.100.99',
      public_ipv6: '2001:db8::99',
      public_domain: 'mobile-99.example.com',
    });

    const { wrapper } = renderWithProviders(
      <div onClick={onCardClick}>
        <NodeEndpointsCell node={node} variant="mobile" />
      </div>,
    );
    render(wrapper);

    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    await user.click(screen.getByText('198.51.100.99'));
    expect(onCardClick).toHaveBeenCalledTimes(1);
  });
});

describe('NodeErrorPopover', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders nothing when there are no errors', () => {
    const { wrapper } = renderWithProviders(<NodeErrorPopover nodeId={1} entries={[]} />);
    render(wrapper);
    expect(screen.queryByTestId('node-error-trigger-1')).not.toBeInTheDocument();
  });

  it('shows unified error count trigger, reveals all full error messages, copies each message, and stops propagation', async () => {
    const user = userEvent.setup({ delay: null });
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);

    const onRowClick = vi.fn();
    const { wrapper } = renderWithProviders(
      <div onClick={onRowClick}>
        <NodeErrorPopover
          nodeId={3}
          entries={[
            {
              id: 'agent',
              title: 'Node error',
              message: 'agent heartbeat delayed: dial tcp 198.51.100.3:9223: i/o timeout',
            },
            {
              id: 'ip-probe',
              title: 'IP probe failed',
              message: '198.51.100.3:8443: tcp dial timeout',
              actionLink: {
                label: 'IP tab',
                to: '/nodes/3',
                search: { tab: 'ip' },
              },
            },
          ]}
        />
      </div>,
    );
    render(wrapper);

    const trigger = screen.getByTestId('node-error-trigger-3');
    expect(trigger).toHaveTextContent('2 errors');

    await user.click(trigger);

    const popover = await screen.findByTestId('node-error-popover-3');
    expect(popover).toHaveTextContent('agent heartbeat delayed: dial tcp 198.51.100.3:9223: i/o timeout');
    expect(popover).toHaveTextContent('198.51.100.3:8443: tcp dial timeout');
    expect(popover).toHaveTextContent('IP tab');

    await user.click(screen.getByTestId('node-error-copy-3-agent'));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(
        'agent heartbeat delayed: dial tcp 198.51.100.3:9223: i/o timeout',
      );
    });

    await user.click(screen.getByTestId('node-error-copy-3-ip-probe'));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('198.51.100.3:8443: tcp dial timeout');
    });
    expect(onRowClick).not.toHaveBeenCalled();
  });
});

describe('NodeMobileCard', () => {
  it('shows Out of service with live link status (no duplicate Disabled) and renders extra IP probe errors', () => {
    const node = makeNode({
      id: 14,
      name: 'disabled-edge-14',
      enabled: false,
      last_seen_at: '2026-12-01T00:10:00Z',
      last_error: '',
    });

    const { wrapper } = renderWithProviders(
      <NodeMobileCard
        node={node}
        extraErrors={[
          {
            id: 'ip-probe',
            title: 'IP probe failed (IPV4)',
            message: 'IPV4 198.51.100.11:8443 — tcp dial timeout',
            actionLink: { label: 'IP tab', to: '/nodes/14', search: { tab: 'ip' } },
          },
        ]}
      />,
    );
    render(wrapper);

    const card = screen.getByTestId('mobile-node-card-14');
    expect(card).toHaveTextContent('Out of service');
    expect(card).toHaveTextContent('Online');
    expect(card).not.toHaveTextContent('Disabled');
    expect(card).toHaveTextContent('IP probe failed (IPV4)');
    expect(card).toHaveTextContent('IPV4 198.51.100.11:8443 — tcp dial timeout');
    expect(card).toHaveTextContent('IP tab');
  });
});

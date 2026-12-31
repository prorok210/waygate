import { describe, expect, it, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Schemas } from '@/api/types';
import { NodeIpChecksDrawer, NodeIpDriftBanner } from '@/modules/nodes';
import { mockMatchMedia } from '@/test/testUtils';
import { makeNode, renderWithProviders } from '@/test/nodeTestHelpers';

function makeCheck(id: number, overrides: Partial<Schemas['IPCheckDTO']> = {}): Schemas['IPCheckDTO'] {
  return {
    id,
    node_id: 1,
    node_name: 'edge-eu-01',
    family: 'ipv4',
    ip: `198.51.100.${(id % 200) + 1}`,
    port: 8443,
    ok: true,
    rtt_ms: 14,
    detail: 'TLS handshake verified',
    checked_at: `2026-12-01T00:${String(id % 60).padStart(2, '0')}:00Z`,
    ...overrides,
  };
}

describe('NodeIpChecksDrawer', () => {
  it('renders 3-column table, inline failure details, sticky Run IP Check button, and progressive load-more slicing', async () => {
    const user = userEvent.setup({ delay: null });
    const onRunCheck = vi.fn();
    const checks: Schemas['IPCheckDTO'][] = [
      makeCheck(1, { ok: true, rtt_ms: 19, ip: '198.51.100.11', port: 443, detail: 'TLS ok' }),
      makeCheck(2, {
        ok: false,
        rtt_ms: 0,
        family: 'ipv6',
        ip: '2001:db8::11',
        port: 443,
        detail: 'dial tcp6: connection refused',
      }),
      ...Array.from({ length: 43 }, (_, idx) => makeCheck(idx + 3)),
    ];

    const { wrapper } = renderWithProviders(
      <NodeIpChecksDrawer
        open
        onOpenChange={vi.fn()}
        node={makeNode({ public_ipv4: '198.51.100.11', public_ipv6: '2001:db8::11' })}
        checks={checks}
        checksLoading={false}
        latestIpv4Check={checks[0]!}
        latestIpv6Check={checks[1]!}
        runCheckPending={false}
        applyDetectedPending={false}
        canSyncDnsAfterApply={false}
        syncDnsReadyAfterApply={false}
        onRunCheck={onRunCheck}
      />,
    );
    render(wrapper);

    const dialog = await screen.findByRole('dialog');
    const runBtn = within(dialog).getByTestId('drawer-run-ip-check-btn');
    await user.click(runBtn);
    expect(onRunCheck).toHaveBeenCalledTimes(1);

    // Summary tiles show compact RTT checkmark and Failed
    expect(within(dialog).getByTestId('node-ip-card-ipv4')).toHaveTextContent('19 ms ✓');
    expect(within(dialog).getByTestId('node-ip-card-ipv6')).toHaveTextContent('Failed');

    // Table has 3 columns and starts with 30 visible rows out of 45
    const table = within(dialog).getByRole('table');
    expect(within(table).getAllByRole('columnheader')).toHaveLength(3);
    expect(within(table).getAllByRole('row')).toHaveLength(31); // 1 header + 30 body rows
    expect(within(table).getByText('198.51.100.11:443')).toBeInTheDocument();
    expect(within(table).getByText('[2001:db8::11]:443')).toBeInTheDocument();
    expect(within(table).getByText('dial tcp6: connection refused')).toBeInTheDocument();

    // Progressive load-more reveals remaining 15 rows
    const loadMoreBtn = within(dialog).getByTestId('ip-checks-load-more-btn');
    expect(loadMoreBtn).toHaveTextContent('15');
    await user.click(loadMoreBtn);
    expect(within(table).getAllByRole('row')).toHaveLength(46);
    expect(within(dialog).queryByTestId('ip-checks-load-more-btn')).not.toBeInTheDocument();
  });

  it('hides Run IP Check for read-only viewers and renders mobile check cards cleanly', async () => {
    const restoreMedia = mockMatchMedia(true);
    try {
      const checks = [
        makeCheck(1, { ok: true, rtt_ms: 12, ip: '198.51.100.11', port: 443 }),
        makeCheck(2, { ok: false, rtt_ms: 0, ip: '2001:db8::11', port: 443, detail: 'timed out' }),
      ];
      const { wrapper } = renderWithProviders(
        <NodeIpChecksDrawer
          open
          onOpenChange={vi.fn()}
          node={makeNode()}
          checks={checks}
          checksLoading={false}
          latestIpv4Check={checks[0]!}
          latestIpv6Check={checks[1]!}
          runCheckPending={false}
          applyDetectedPending={false}
          canSyncDnsAfterApply={false}
          syncDnsReadyAfterApply={false}
          onRunCheck={vi.fn()}
          canMutate={false}
        />,
      );
      render(wrapper);

      const dialog = await screen.findByRole('dialog');
      expect(within(dialog).queryByTestId('drawer-run-ip-check-btn')).not.toBeInTheDocument();
      const mobileCards = within(dialog).getByTestId('datatable-mobile-cards');
      expect(within(mobileCards).getByText('12 ms ✓')).toBeInTheDocument();
      expect(within(mobileCards).getByText('timed out')).toBeInTheDocument();
    } finally {
      restoreMedia();
    }
  });
});

describe('NodeIpDriftBanner', () => {
  it('renders nothing without drift and submits syncDnsAfter state when applying detected IPs', async () => {
    const user = userEvent.setup({ delay: null });
    const onApply = vi.fn();

    const clean = renderWithProviders(<NodeIpDriftBanner node={makeNode()} onApplyDetectedIp={onApply} />);
    const { unmount } = render(clean.wrapper);
    expect(screen.queryByTestId('host-ip-drift-banner')).not.toBeInTheDocument();
    unmount();

    const driftedNode = makeNode({
      public_ipv4: '198.51.100.11',
      detected_ipv4: '203.0.113.42',
      ipv4_drift: true,
    });
    const { wrapper } = renderWithProviders(
      <NodeIpDriftBanner
        node={driftedNode}
        canSyncDnsAfterApply
        syncDnsReadyAfterApply
        onApplyDetectedIp={onApply}
      />,
    );
    render(wrapper);

    expect(screen.getByTestId('host-ip-drift-banner')).toHaveTextContent(
      'IPv4: 198.51.100.11 → 203.0.113.42',
    );
    const syncSwitch = screen.getByRole('switch', { name: 'Sync DNS after applying' });
    expect(syncSwitch).toBeChecked();

    await user.click(screen.getByTestId('apply-detected-ip-btn'));
    expect(onApply).toHaveBeenLastCalledWith(true);

    await user.click(syncSwitch);
    expect(syncSwitch).not.toBeChecked();
    await user.click(screen.getByTestId('apply-detected-ip-btn'));
    expect(onApply).toHaveBeenLastCalledWith(false);
  });
});

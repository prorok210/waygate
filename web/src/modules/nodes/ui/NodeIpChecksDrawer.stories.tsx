import { expect, fn, userEvent, within } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { NodeIpChecksDrawer } from './NodeIpChecksDrawer';
import { NodeIpDriftBanner } from './NodeIpDriftBanner';

const detail1 = buildMockNodeDetail(1)!;
const detail3 = buildMockNodeDetail(3)!;

const MANY_CHECKS: Schemas['IPCheckDTO'][] = Array.from({ length: 42 }, (_, idx) => {
  const isV6 = idx % 2 === 1;
  const failed = idx === 1;
  return {
    id: 500 + idx,
    node_id: detail1.node.id,
    node_name: detail1.node.name,
    family: isV6 ? 'ipv6' : 'ipv4',
    ip: isV6 ? '2001:db8::10' : '192.0.2.10',
    port: 8443,
    ok: !failed,
    rtt_ms: failed ? 0 : isV6 ? 19 : 14,
    detail: failed
      ? 'dial tcp6 [2001:db8::10]:8443: connect: network is unreachable'
      : 'TLS handshake verified',
    checked_at: `2026-12-02T14:${String(59 - (idx % 60)).padStart(2, '0')}:00Z`,
  };
});

const meta = preview.meta({
  title: 'Nodes/NodeIpChecksDrawer',
  component: NodeIpChecksDrawer,
  parameters: { layout: 'fullscreen' },
  args: {
    open: true,
    onOpenChange: fn(),
    node: detail1.node,
    checks: MANY_CHECKS,
    checksLoading: false,
    latestIpv4Check: MANY_CHECKS[0]!,
    latestIpv6Check: MANY_CHECKS[1]!,
    runCheckPending: false,
    applyDetectedPending: false,
    canSyncDnsAfterApply: false,
    syncDnsReadyAfterApply: false,
    onRunCheck: fn(),
    onApplyDetectedIp: fn(),
  },
});

export const ProgressiveHistoryWithFailure = meta.story({
  play: async () => {
    const body = within(document.body);
    const dialog = await body.findByRole('dialog');
    await expect(within(dialog).getByTestId('drawer-run-ip-check-btn')).toBeVisible();
    await expect(within(dialog).getByTestId('node-ip-card-ipv4')).toHaveTextContent('14 ms ✓');
    await expect(
      within(dialog).getByText('dial tcp6 [2001:db8::10]:8443: connect: network is unreachable'),
    ).toBeVisible();
    const loadMore = within(dialog).getByTestId('ip-checks-load-more-btn');
    await userEvent.click(loadMore);
    await expect(within(dialog).queryByTestId('ip-checks-load-more-btn')).toBeNull();
  },
});

export const WithDriftAndDnsSync = meta.story({
  args: {
    node: detail3.node,
    checks: MANY_CHECKS.slice(0, 4),
    canSyncDnsAfterApply: true,
    syncDnsReadyAfterApply: true,
  },
});

export const EmptyHistory = meta.story({
  args: {
    checks: [],
    latestIpv4Check: null,
    latestIpv6Check: null,
  },
});

export const DriftBannerStandalone = meta.story({
  parameters: { layout: 'padded' },
  render: () => (
    <NodeIpDriftBanner
      node={detail3.node}
      canSyncDnsAfterApply
      syncDnsReadyAfterApply
      onApplyDetectedIp={fn()}
    />
  ),
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});

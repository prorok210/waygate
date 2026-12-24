import { describe, expect, it } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import type { Schemas } from '@/api/types';
import {
  NodeCoreAvailabilityStrip,
  buildCoreAvailabilityBuckets,
  classifyCoreUptime,
  computeCoreUptimePct,
} from '@/modules/nodes';
import { renderWithProviders } from '@/test/nodeTestHelpers';

function makePoint(ts: number, xrayUpRatio: number): Schemas['MetricPointDTO'] {
  return {
    ts,
    cpu_pct: 20,
    mem_used_bytes: 512 * 1024 ** 2,
    mem_total_bytes: 2 * 1024 ** 3,
    net_rx_bps: 100_000,
    net_tx_bps: 200_000,
    disk_used_pct: 30,
    load1: 0.4,
    xray_up_ratio: xrayUpRatio,
    active_users: 5,
  };
}

describe('Core availability model & NodeCoreAvailabilityStrip', () => {
  it('builds sorted availability buckets and classifies 100%, degraded, and outage summaries', () => {
    const points = [makePoint(1700000120, 0), makePoint(1700000000, 1), makePoint(1700000060, 0.5)];

    const buckets = buildCoreAvailabilityBuckets(points);
    expect(buckets.map((b) => [b.ts, b.state])).toEqual([
      [1700000000, 'up'],
      [1700000060, 'degraded'],
      [1700000120, 'down'],
    ]);

    const pct = computeCoreUptimePct(points);
    expect(pct).toBeCloseTo(50, 1);

    const critSummary = classifyCoreUptime(pct, buckets);
    expect(critSummary).toMatchObject({
      value: '50.0%',
      tone: 'crit',
      downCount: 1,
      degradedCount: 1,
      totalCount: 3,
    });

    const okSummary = classifyCoreUptime(100, [buckets[0]!]);
    expect(okSummary).toMatchObject({ value: '100%', tone: 'ok', downCount: 0, degradedCount: 0 });
    expect(classifyCoreUptime(null)).toBeNull();
    expect(computeCoreUptimePct([])).toBeNull();
  });

  it('renders interactive bucket bars with focus/hover readout and degrades cleanly when empty', () => {
    const points = [makePoint(1700000000, 1), makePoint(1700000060, 0.6), makePoint(1700000120, 0)];
    const buckets = buildCoreAvailabilityBuckets(points);
    const summary = classifyCoreUptime(computeCoreUptimePct(points), buckets);

    const { rerender } = render(
      renderWithProviders(
        <NodeCoreAvailabilityStrip buckets={buckets} summary={summary} range="1h" coreLabel="Xray" />,
      ).wrapper,
    );

    expect(screen.getByTestId('node-core-availability-pct')).toHaveTextContent('53.3%');
    expect(screen.getByTestId('node-core-availability-readout')).toHaveTextContent('1 degraded');
    expect(screen.getByTestId('node-core-availability-readout')).toHaveTextContent('1 down');

    const buttons = screen.getAllByRole('button');
    expect(buttons).toHaveLength(3);
    fireEvent.focus(buttons[1]!);
    expect(screen.getByTestId('node-core-availability-tooltip')).toHaveTextContent(
      '60% uptime · partial outage',
    );

    fireEvent.blur(buttons[1]!);
    expect(screen.queryByTestId('node-core-availability-tooltip')).not.toBeInTheDocument();
    expect(screen.getByTestId('node-core-availability-readout')).toHaveTextContent('1 down');

    // Empty buckets returns null without crashing
    rerender(
      renderWithProviders(<NodeCoreAvailabilityStrip buckets={[]} summary={null} range="1h" />).wrapper,
    );
    expect(screen.queryByTestId('node-core-availability-strip')).not.toBeInTheDocument();
  });
});

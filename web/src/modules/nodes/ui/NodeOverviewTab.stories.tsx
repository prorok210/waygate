import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { TimeseriesRange } from '@/api/types';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { buildMockTimeseries } from '@/app/mocks/fixturesOps';
import { NodeOverviewTab, type NodeOverviewTabProps } from './NodeOverviewTab';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;
const agentOnlyDetail = buildMockNodeDetail(4)!;

function NodeOverviewTabDemo(args: NodeOverviewTabProps) {
  const [range, setRange] = useState<TimeseriesRange>(args.range);
  const points = buildMockTimeseries(args.detail.node.id, range).points;
  return <NodeOverviewTab {...args} range={range} onRangeChange={setRange} points={points} />;
}

const meta = preview.meta({
  title: 'Nodes/NodeOverviewTab',
  component: NodeOverviewTab,
  args: {
    detail: xrayDetail,
    points: buildMockTimeseries(1, '1h').points,
    range: '1h' as TimeseriesRange,
    onRangeChange: fn(),
    loading: false,
    error: null,
    onRetry: fn(),
  },
});

export const XrayFullTelemetry = meta.story({
  render: (args) => <NodeOverviewTabDemo {...args} />,
});

export const HAProxyNoActiveUsers = meta.story({
  args: {
    detail: haproxyDetail,
    points: buildMockTimeseries(2, '1h').points,
  },
});

export const AgentOnlyNode = meta.story({
  args: {
    detail: agentOnlyDetail,
    points: buildMockTimeseries(4, '1h', { coreConfigured: false }).points,
    onOpenCoreTab: fn(),
  },
});

export const LoadingTelemetry = meta.story({
  args: {
    loading: true,
    points: [],
  },
});

export const TelemetryError = meta.story({
  args: {
    error: 'Metrics database query failed (500 internal_error).',
    points: [],
  },
});

export const EmptyMetrics = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: null,
    },
    points: [],
  },
});

export const LargeValuesAndLongStringsOverflow = meta.story({
  render: (args) => (
    <div className="max-w-[780px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: {
        ts: buildMockTimeseries(1, '1h').points.at(-1)!.ts,
        cpu_pct: 99.4,
        mem_used_bytes: Math.round(984.6 * 1024 ** 3),
        mem_total_bytes: Math.round(1.25 * 1024 ** 4),
        net_rx_bps: 785_000_000,
        net_tx_bps: 446_250_000,
        disk_used_pct: 94.8,
        load1: 128.45,
        xray_up: true,
        active_users: 124_800,
      },
    },
    points: buildMockTimeseries(1, '1h').points.map((pt, idx) => ({
      ...pt,
      cpu_pct: 88 + (idx % 11),
      mem_used_bytes: Math.round((860 + idx * 5.5) * 1024 ** 3),
      mem_total_bytes: Math.round(1.25 * 1024 ** 4),
      net_rx_bps: Math.round((620 + idx * 8) * 1_000_000),
      net_tx_bps: Math.round((390 + idx * 4) * 1_000_000),
      disk_used_pct: 91.2 + idx * 0.15,
      load1: 112.4 + idx * 0.75,
      active_users: 118_500 + idx * 320,
    })),
  },
});

export const LongErrorMessageOverflow = meta.story({
  render: (args) => (
    <div className="max-w-[420px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
  args: {
    error:
      'rpc error: code = Unavailable desc = connection error: desc = transport: Error while dialing tcp [2001:db8::10]:9443: tls: server_certificate_chain_verification_failed_against_control_plane_root_ca_authority',
    points: [],
  },
});

export const MobileViewport = meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeOverviewTabDemo {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeOverviewTabDemo {...args} />,
});

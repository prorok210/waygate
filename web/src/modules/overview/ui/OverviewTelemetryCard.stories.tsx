import { useMemo, useState } from 'react';
import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { MOCK_NODES, STORY_NOW_UNIX } from '@/app/mocks/fixtures';
import { buildMockTimeseries } from '@/app/mocks/fixturesOps';
import {
  aggregateClusterTimeseries,
  extractOverviewTelemetrySeries,
  type TelemetryMetricKey,
} from '../model/telemetrySeries';
import { OverviewTelemetryCard, type OverviewTelemetryCardProps } from './OverviewTelemetryCard';

const CLUSTER_RAW_POINTS = aggregateClusterTimeseries(
  MOCK_NODES.map((n) => buildMockTimeseries(n.id, '1h').points),
  '1h',
);

const DEFAULT_TABS = [
  { value: 'throughput', label: 'Throughput' },
  { value: 'cpu', label: 'CPU %' },
  { value: 'ram', label: 'RAM' },
  { value: 'users', label: 'Active Users' },
];

function buildLowTrafficPoints(): Schemas['MetricPointDTO'][] {
  return Array.from({ length: 16 }, (_, i) => ({
    ts: STORY_NOW_UNIX - (15 - i) * 180,
    cpu_pct: 12 + (i % 5),
    mem_used_bytes: 512 * 1024 ** 2 + i * 16 * 1024 ** 2,
    mem_total_bytes: 2 * 1024 ** 3,
    net_rx_bps: 35_000 + Math.round(Math.sin(i * 0.5) * 15_000),
    net_tx_bps: 22_000 + Math.round(Math.cos(i * 0.4) * 10_000),
    disk_used_pct: 24,
    load1: 0.18,
    xray_up_ratio: 1,
    active_users: 3 + (i % 4),
  }));
}

function buildHighTrafficPoints(): Schemas['MetricPointDTO'][] {
  return Array.from({ length: 16 }, (_, i) => ({
    ts: STORY_NOW_UNIX - (15 - i) * 180,
    cpu_pct: 64 + Math.sin(i * 0.4) * 12,
    mem_used_bytes: Math.round((8.4 + Math.sin(i * 0.35) * 1.1) * 1024 ** 3),
    mem_total_bytes: 12 * 1024 ** 3,
    net_rx_bps: Math.round((180 + Math.sin(i * 0.5) * 45) * 1_000_000),
    net_tx_bps: Math.round((140 + Math.cos(i * 0.4) * 32) * 1_000_000),
    disk_used_pct: 42,
    load1: 1.85,
    xray_up_ratio: 1,
    active_users: 145 + i * 3,
  }));
}

function OverviewTelemetryCardDemo(
  args: OverviewTelemetryCardProps & { rawPoints?: readonly Schemas['MetricPointDTO'][] },
) {
  const [target, setTarget] = useState<'all' | number>(args.selectedTarget ?? 'all');
  const [metric, setMetric] = useState<TelemetryMetricKey>(args.activeMetric ?? 'throughput');
  const [range, setRange] = useState<Schemas['TimeseriesRange']>(args.range ?? '1h');

  const rawPoints = useMemo(() => {
    if (args.rawPoints) return args.rawPoints;
    if (target === 'all') {
      return aggregateClusterTimeseries(
        MOCK_NODES.map((n) => buildMockTimeseries(n.id, range).points),
        range,
      );
    }
    return buildMockTimeseries(target, range).points;
  }, [args.rawPoints, range, target]);

  const series = useMemo(() => extractOverviewTelemetrySeries(rawPoints, metric), [metric, rawPoints]);

  const labels = useMemo(() => {
    if (metric === 'throughput') return { primary: 'RX', secondary: 'TX (dashed)' };
    if (metric === 'cpu') return { primary: 'CPU %', secondary: null };
    if (metric === 'ram') return { primary: 'RAM', secondary: null };
    return { primary: 'Active Users', secondary: null };
  }, [metric]);

  return (
    <OverviewTelemetryCard
      {...args}
      selectedTarget={target}
      onSelectTarget={setTarget}
      activeMetric={metric}
      onMetricChange={setMetric}
      range={range}
      onRangeChange={setRange}
      series={series}
      labels={labels}
    />
  );
}

const meta = preview.meta({
  title: 'Overview/OverviewTelemetryCard',
  component: OverviewTelemetryCard,
  args: {
    nodes: MOCK_NODES,
    selectedTarget: 'all' as const,
    onSelectTarget: fn(),
    activeMetric: 'throughput' as const,
    onMetricChange: fn(),
    range: '1h' as Schemas['TimeseriesRange'],
    onRangeChange: fn(),
    series: extractOverviewTelemetrySeries(CLUSTER_RAW_POINTS, 'throughput'),
    labels: {
      primary: 'RX',
      secondary: 'TX (dashed)',
    },
    tabs: DEFAULT_TABS,
    loading: false,
    error: null,
    onRetry: fn(),
  },
});

export const ClusterInteractive = meta.story({
  render: (args) => <OverviewTelemetryCardDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole('tab', { name: 'RAM' }));
    const tooltip = canvas.getByTestId('telemetry-chart-tooltip');
    await expect(tooltip.textContent).toMatch(/GiB|MiB/);
    await expect(tooltip.textContent).not.toContain('% vs avg');

    await userEvent.click(canvas.getByRole('tab', { name: 'Active Users' }));
    await expect(canvas.getByTestId('telemetry-chart-tooltip')).toHaveTextContent(/users/);
  },
});

export const RamCapacityView = meta.story({
  args: {
    activeMetric: 'ram' as const,
    series: extractOverviewTelemetrySeries(CLUSTER_RAW_POINTS, 'ram'),
    labels: { primary: 'RAM', secondary: null },
  },
});

export const SingleNodeSelected = meta.story({
  args: {
    selectedTarget: 1,
    series: extractOverviewTelemetrySeries(buildMockTimeseries(1, '1h').points, 'throughput'),
  },
});

export const HighTrafficGbps = meta.story({
  args: {
    series: extractOverviewTelemetrySeries(buildHighTrafficPoints(), 'throughput'),
  },
});

export const LowTrafficKbps = meta.story({
  args: {
    series: extractOverviewTelemetrySeries(buildLowTrafficPoints(), 'throughput'),
  },
});

export const LoadingState = meta.story({
  args: {
    loading: true,
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
});

export const ErrorState = meta.story({
  args: {
    error: 'Unable to aggregate timeseries from 2 unreachable agents.',
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
});

export const EmptyState = meta.story({
  args: {
    series: extractOverviewTelemetrySeries([], 'throughput'),
  },
});

export const MobileViewport = meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <OverviewTelemetryCardDemo {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    activeMetric: 'ram' as const,
    series: extractOverviewTelemetrySeries(CLUSTER_RAW_POINTS, 'ram'),
    labels: { primary: 'RAM', secondary: null },
    tabs: [
      { value: 'throughput', label: 'Трафик' },
      { value: 'cpu', label: 'CPU %' },
      { value: 'ram', label: 'RAM' },
      { value: 'users', label: 'Активные пользователи' },
    ],
  },
});

export const LongNodeNamesOverflow = meta.story({
  args: {
    nodes: MOCK_NODES.map((node, index) => ({
      ...node,
      name: `eu-west-frankfurt-high-density-gateway-relay-${index + 1}-production`,
      public_domain: `edge-${index + 1}.cluster-relay.example.com`,
    })),
    selectedTarget: MOCK_NODES[0]!.id,
    labels: {
      primary: 'Inbound Client Ingress (RX bps)',
      secondary: 'Outbound Upstream Transit (TX bps)',
    },
    series: extractOverviewTelemetrySeries(buildMockTimeseries(MOCK_NODES[0]!.id, '1h').points, 'throughput'),
  },
});

import { useState } from 'react';
import { expect, fireEvent, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import {
  formatBytes,
  formatBytesAxisTick,
  formatThroughputAxisTick,
  formatThroughputBitsPerSec,
} from '@/common/format';
import { niceBinaryBytesMax, niceDecimalMax, niceIntegerMax } from '@/common/telemetryScale';
import {
  TelemetryChart,
  type TelemetryChartProps,
  type TelemetryRange,
  type TelemetrySeriesPoint,
} from './index';

const BASE_UNIX = 1_796_223_600;

const THROUGHPUT_POINTS: TelemetrySeriesPoint[] = Array.from({ length: 18 }, (_, i) => ({
  ts: BASE_UNIX - (17 - i) * 180,
  primary: Math.round((85 + Math.sin(i * 0.5) * 42 + i * 2.5) * 1_000_000),
  secondary: Math.round((62 + Math.cos(i * 0.4) * 28 + i * 1.8) * 1_000_000),
}));

const GIB = 1024 ** 3;
const RAM_POINTS: TelemetrySeriesPoint[] = Array.from({ length: 16 }, (_, i) => ({
  ts: BASE_UNIX - (15 - i) * 180,
  primary: Math.round((1.6 + Math.sin(i * 0.45) * 0.45 + i * 0.04) * GIB),
  total: 4 * GIB,
}));

const USERS_POINTS: TelemetrySeriesPoint[] = Array.from({ length: 14 }, (_, i) => ({
  ts: BASE_UNIX - (13 - i) * 180,
  primary: Math.max(2, Math.round(14 + Math.sin(i * 0.6) * 8 + i * 0.4)),
}));

const GAPPED_POINTS: TelemetrySeriesPoint[] = [
  { ts: BASE_UNIX - 3000, primary: 38_000_000, secondary: 24_000_000 },
  { ts: BASE_UNIX - 2940, primary: 52_000_000, secondary: 31_000_000 },
  { ts: BASE_UNIX - 2880, primary: 64_000_000, secondary: 40_000_000 },
  { ts: BASE_UNIX - 2820, primary: 49_000_000, secondary: 34_000_000 },
  // 25-minute telemetry gap
  { ts: BASE_UNIX - 1320, primary: 74_000_000, secondary: 52_000_000 },
  { ts: BASE_UNIX - 1260, primary: 92_000_000, secondary: 60_000_000 },
  { ts: BASE_UNIX - 1200, primary: 81_000_000, secondary: 54_000_000 },
];

function TelemetryChartDemo(args: TelemetryChartProps) {
  const [range, setRange] = useState<TelemetryRange>('1h');
  const [tab, setTab] = useState('throughput');
  return (
    <TelemetryChart
      {...args}
      range={range}
      onRangeChange={setRange}
      activeTab={tab}
      onTabChange={setTab}
      tabs={[
        { value: 'throughput', label: 'Throughput' },
        { value: 'cpu', label: 'CPU %' },
        { value: 'ram', label: 'RAM' },
      ]}
      tableToggleLabels={{ showTable: 'Show Table', showChart: 'Show Chart' }}
    />
  );
}

const throughputYMax = niceDecimalMax(160_000_000);
const ramYMax = niceBinaryBytesMax(3 * GIB, 4 * GIB);
const usersYMax = niceIntegerMax(24);

const meta = preview.meta({
  title: 'UI/TelemetryChart',
  component: TelemetryChart,
  args: {
    title: 'Cluster Throughput',
    points: THROUGHPUT_POINTS,
    primaryLabel: 'Inbound RX',
    secondaryLabel: 'Outbound TX',
    unit: 'bps',
    yAxisMax: throughputYMax,
    formatValue: formatThroughputBitsPerSec,
    formatAxisTick: (v: number) => formatThroughputAxisTick(v, throughputYMax),
  },
});

export const Interactive = meta.story({
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const plotSurface = canvas.getByTestId('telemetry-plot-surface');
    const rect = plotSurface.getBoundingClientRect();
    await fireEvent.pointerMove(plotSurface, {
      clientX: rect.left + rect.width * 0.42,
      clientY: rect.top + rect.height * 0.5,
    });
    const tooltip = canvas.getByTestId('telemetry-chart-tooltip');
    await expect(tooltip).toBeVisible();
    await expect(tooltip.textContent).not.toContain('% vs avg');

    await fireEvent.pointerLeave(plotSurface);
    const tableBtn = canvas.getByRole('button', { name: 'Show Table' });
    await userEvent.click(tableBtn);
    await expect(canvas.getByRole('table')).toBeVisible();
    await userEvent.click(canvas.getByRole('button', { name: 'Show Chart' }));
  },
});

export const MemoryBytesWithCapacity = meta.story({
  args: {
    title: 'Memory Usage',
    points: RAM_POINTS,
    primaryLabel: 'RAM',
    secondaryLabel: null,
    primaryColor: 'purple',
    unit: 'bytes',
    yAxisMax: ramYMax,
    headlineValue: '2.2',
    headlineUnit: 'GiB / 4.0 GiB',
    formatValue: formatBytes,
    formatTotal: formatBytes,
    formatAxisTick: (v: number) => formatBytesAxisTick(v, ramYMax),
    onRangeChange: fn(),
  },
});

export const ActiveUsersIntegerScale = meta.story({
  args: {
    title: 'Active Users',
    points: USERS_POINTS,
    primaryLabel: 'Active Users',
    secondaryLabel: null,
    primaryColor: 'purple',
    unit: 'users',
    yAxisMax: usersYMax,
    headlineValue: '19',
    headlineUnit: 'users',
    formatValue: (v: number) => `${Math.round(v)} users`,
    formatAxisTick: (v: number) => (v === 0 ? '0' : `${Math.round(v)} users`),
    onRangeChange: fn(),
  },
});

export const DataGapsAndNoSample = meta.story({
  args: {
    title: 'Throughput With Collector Gap',
    points: GAPPED_POINTS,
    primaryLabel: 'Inbound RX',
    secondaryLabel: 'Outbound TX',
    unit: 'bps',
    yAxisMax: niceDecimalMax(100_000_000),
    formatValue: formatThroughputBitsPerSec,
    formatAxisTick: (v: number) => formatThroughputAxisTick(v, niceDecimalMax(100_000_000)),
    onRangeChange: fn(),
  },
  play: async ({ canvas }) => {
    const plotSurface = canvas.getByTestId('telemetry-plot-surface');
    const rect = plotSurface.getBoundingClientRect();
    await fireEvent.pointerMove(plotSurface, {
      clientX: rect.left + rect.width * 0.5,
      clientY: rect.top + rect.height * 0.5,
    });
    await expect(canvas.getByTestId('telemetry-chart-tooltip')).toHaveTextContent('No sample');
  },
});

export const SinglePoint = meta.story({
  args: {
    title: 'Single Telemetry Sample',
    points: [THROUGHPUT_POINTS[0]!],
    onRangeChange: fn(),
  },
});

export const EmptyState = meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    onRangeChange: fn(),
  },
});

export const LoadingState = meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    loading: true,
    onRangeChange: fn(),
  },
});

export const ErrorState = meta.story({
  args: {
    title: 'Cluster Throughput',
    points: [],
    error: 'Control plane metrics collector timed out after 5s.',
    onRetry: fn(),
    onRangeChange: fn(),
  },
});

export const MobileViewport = meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <TelemetryChartDemo {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    title: 'Трафик кластера',
    primaryLabel: 'Входящий RX',
    secondaryLabel: 'Исходящий TX',
    labels: {
      peak: 'Пик',
      vsAvg: 'к сред.',
      vsPrefix: 'к',
      noSample: 'Нет данных',
      timestampUtc: 'Время (UTC)',
      telemetryError: 'ОШИБКА ТЕЛЕМЕТРИИ',
      retry: 'Повторить',
      windowAvg: 'Среднее за окно',
    },
    tableToggleLabels: { showTable: 'Таблица', showChart: 'График' },
    onRangeChange: fn(),
  },
});

export const LongStringsOverflow = meta.story({
  args: {
    title: 'Cluster Inbound & Outbound Relay Telemetry Throughput Window',
    badge: 'eu-frankfurt-high-capacity-relay-01.subdomain.example.com',
    primaryLabel: 'Inbound Client Ingress (RX bps)',
    secondaryLabel: 'Outbound Upstream Transit (TX bps)',
    unit: 'bps',
    yAxisMax: throughputYMax,
    formatValue: formatThroughputBitsPerSec,
    formatAxisTick: (v: number) => formatThroughputAxisTick(v, throughputYMax),
    averageLabel: 'Rolling 60-minute Cluster Mean',
    onRangeChange: fn(),
  },
});

export const WithBadgeAndDeltaPill = meta.story({
  args: {
    badge: 'xray',
    headlineValue: '148.4',
    headlineUnit: 'Mbps',
  },
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvasElement }) => {
    const lowerBadge = canvasElement.querySelector('.waygate-pill .waygate-pill-label-lower');
    await expect(lowerBadge).not.toBeNull();
    await expect(canvasElement.querySelectorAll('.waygate-pill').length).toBeGreaterThanOrEqual(3);
  },
});

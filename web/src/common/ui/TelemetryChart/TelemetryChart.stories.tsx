import { useState } from 'react';
import { expect } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import {
  TelemetryChart,
  type TelemetryChartProps,
  type TelemetryRange,
  type TelemetrySeriesPoint,
} from './index';

const BASE_UNIX = 1_796_223_600;
const POINTS: TelemetrySeriesPoint[] = Array.from({ length: 18 }, (_, i) => ({
  ts: BASE_UNIX - (17 - i) * 180,
  primary: Number((28 + Math.sin(i * 0.5) * 11 + i * 0.4).toFixed(1)),
  secondary: Number((35 + Math.cos(i * 0.4) * 9 + i * 0.3).toFixed(1)),
}));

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
        { value: 'cpu', label: 'CPU' },
        { value: 'ram', label: 'RAM' },
      ]}
      tableToggleLabels={{ showTable: 'Show Table', showChart: 'Show Chart' }}
    />
  );
}

const meta = preview.meta({
  title: 'UI/TelemetryChart',
  component: TelemetryChart,
  args: {
    title: 'Cluster Throughput',
    points: POINTS,
    primaryLabel: 'Inbound RX',
    secondaryLabel: 'Outbound TX',
    unit: 'Mbps',
  },
});

export const Interactive = meta.story({
  render: (args) => <TelemetryChartDemo {...args} />,
  play: async ({ canvas, userEvent }) => {
    const tableBtn = canvas.getByRole('button', { name: 'Show Table' });
    await userEvent.click(tableBtn);
    await expect(canvas.getByRole('table')).toBeVisible();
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

export const Loading = meta.story({
  args: {
    loading: true,
    badge: 'haproxy',
  },
});

export const ErrorState = meta.story({
  args: {
    error: 'Telemetry stream timed out (504)',
    onRetry: () => undefined,
  },
});

export const Empty = meta.story({
  args: {
    points: [],
  },
});

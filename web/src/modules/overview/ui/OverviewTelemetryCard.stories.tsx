import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { TimeseriesRange } from '@/api/types';
import { MOCK_NODES, STORY_NOW_UNIX } from '@/app/mocks/fixtures';
import { OverviewTelemetryCard, type OverviewTelemetryCardProps } from './OverviewTelemetryCard';

const POINTS = Array.from({ length: 18 }, (_, i) => ({
  ts: STORY_NOW_UNIX - (17 - i) * 180,
  primary: Number((42 + Math.sin(i * 0.45) * 12).toFixed(1)),
  secondary: Number((54 + Math.cos(i * 0.35) * 10).toFixed(1)),
}));

function OverviewTelemetryCardDemo(args: OverviewTelemetryCardProps) {
  const [target, setTarget] = useState<'all' | number>('all');
  const [range, setRange] = useState<TimeseriesRange>('1h');
  return (
    <OverviewTelemetryCard
      {...args}
      selectedTarget={target}
      onSelectTarget={setTarget}
      range={range}
      onRangeChange={setRange}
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
    range: '1h' as TimeseriesRange,
    onRangeChange: fn(),
    series: {
      metric: 'throughput' as const,
      unit: 'Mbps',
      points: POINTS,
      hasSecondary: true,
    },
    labels: {
      primary: 'Inbound RX',
      secondary: 'Outbound TX',
    },
    tabs: [
      { value: 'throughput', label: 'Throughput' },
      { value: 'cpu', label: 'CPU' },
      { value: 'ram', label: 'RAM' },
      { value: 'users', label: 'Active Users' },
    ],
    loading: false,
    error: null,
    onRetry: fn(),
  },
});

export const ClusterDefault = meta.story({
  render: (args) => <OverviewTelemetryCardDemo {...args} />,
});

export const SingleNodeSelected = meta.story({
  args: {
    selectedTarget: 1,
  },
});

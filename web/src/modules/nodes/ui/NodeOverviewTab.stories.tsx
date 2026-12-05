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

export const LongNodeNamesOverflow = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'eu-west-frankfurt-very-long-edge-gateway-node-identifier-01',
        public_domain: 'edge-gateway-frankfurt-cluster-primary-ingress.subdomain.example.com',
      },
    },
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

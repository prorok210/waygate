import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { Schemas } from '@/api/types';
import { buildMockNodeDetail } from '@/app/mocks/fixturesNodeDetail';
import { buildMockTimeseries } from '@/app/mocks/fixturesOps';
import { NodeTelemetryTab, type NodeTelemetryTabProps } from './NodeTelemetryTab';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;

function NodeTelemetryTabDemo(args: NodeTelemetryTabProps) {
  const [range, setRange] = useState<Schemas['TimeseriesRange']>(args.range);
  const points = buildMockTimeseries(args.detail.node.id, range).points;
  return <NodeTelemetryTab {...args} range={range} onRangeChange={setRange} points={points} />;
}

const meta = preview.meta({
  title: 'Nodes/NodeTelemetryTab',
  component: NodeTelemetryTab,
  args: {
    detail: xrayDetail,
    points: buildMockTimeseries(1, '24h').points,
    range: '24h' as Schemas['TimeseriesRange'],
    onRangeChange: fn(),
    loading: false,
    error: null,
    onRetry: fn(),
  },
});

export const XrayTelemetry = meta.story({
  render: (args) => <NodeTelemetryTabDemo {...args} />,
});

export const HAProxyTelemetry = meta.story({
  args: {
    detail: haproxyDetail,
    points: buildMockTimeseries(2, '24h').points,
  },
});

export const SingboxTelemetry = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'singbox',
        core_configured: true,
        core_running: true,
        traffic_stats_mode: 'v2ray_api',
        last_core_version: '1.12.0',
        last_xray_version: '',
        installed_cores: [
          {
            type: 'singbox',
            available: true,
            version: '1.12.0',
            service_active: true,
            managed: true,
            build_tags: { known: true, has_v2ray_api: true, has_clash_api: true },
          },
        ],
      },
      xray_status: {
        ...xrayDetail.xray_status,
        xray_up: true,
        last_xray_version: '',
      },
    },
    points: buildMockTimeseries(1, '24h').points,
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
});

export const SingboxOfficialBuildTelemetry = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'singbox',
        core_configured: true,
        core_running: true,
        traffic_stats_mode: 'clash_api',
        last_core_version: '1.12.0',
        last_xray_version: '',
        installed_cores: [
          {
            type: 'singbox',
            available: true,
            version: '1.12.0',
            service_active: true,
            managed: true,
            build_tags: { known: true, has_v2ray_api: false, has_clash_api: true },
          },
        ],
      },
      xray_status: {
        ...xrayDetail.xray_status,
        xray_up: true,
        last_xray_version: '',
      },
    },
    points: buildMockTimeseries(1, '24h').points,
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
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

export const MobileViewport = meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeTelemetryTabDemo {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <NodeTelemetryTabDemo {...args} />,
});

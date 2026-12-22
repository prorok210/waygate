import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { buildMockNodeDetail, buildMockNodeHostInfo } from '@/app/mocks/fixturesNodeDetail';
import { NodeOverviewTab } from './NodeOverviewTab';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;
const agentOnlyDetail = buildMockNodeDetail(4)!;
const defaultHostInfo = buildMockNodeHostInfo(1)!;

const meta = preview.meta({
  title: 'Nodes/NodeOverviewTab',
  component: NodeOverviewTab,
  args: {
    detail: xrayDetail,
    hostInfo: defaultHostInfo,
    hostInfoLoading: false,
    hostInfoFetching: false,
    hostInfoError: null,
    onRefreshHostInfo: fn(),
    onOpenCoreTab: fn(),
    onOpenProvidersTab: fn(),
  },
});

export const XrayFullOverview = meta.story();

export const HAProxyNoActiveUsers = meta.story({
  args: {
    detail: haproxyDetail,
    hostInfo: buildMockNodeHostInfo(2)!,
  },
});

export const AgentOnlyNode = meta.story({
  args: {
    detail: agentOnlyDetail,
    hostInfo: buildMockNodeHostInfo(4)!,
  },
});

export const HostInfoLoading = meta.story({
  args: {
    hostInfo: undefined,
    hostInfoLoading: true,
  },
});

export const HostInfoError = meta.story({
  args: {
    hostInfo: undefined,
    hostInfoError: {
      code: 'agent_unreachable',
      message: 'Failed to reach node agent hostinfo endpoint (502 bad_gateway).',
    },
  },
});

export const EmptyMetrics = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      latest_metrics: null,
    },
  },
});

export const MobileViewport = meta.story({
  render: (args) => (
    <div className="max-w-[358px]">
      <NodeOverviewTab {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});

export const OwnerCanRevokeCertificate = meta.story({
  args: {
    canRevokeCert: true,
    onRevokeCert: fn(),
  },
});

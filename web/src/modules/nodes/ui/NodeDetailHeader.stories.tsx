import preview from '../../../../.storybook/preview';
import { buildMockNodeDetail, buildMockNodeHostInfo } from '@/app/mocks/fixturesNodeDetail';
import { NodeDetailHeader, NodeDetailNotices } from './NodeDetailHeader';

const xrayDetail = buildMockNodeDetail(1)!;
const haproxyDetail = buildMockNodeDetail(2)!;
const defaultHostInfo = buildMockNodeHostInfo(1)!;

const meta = preview.meta({
  title: 'Nodes/NodeDetailHeader',
  component: NodeDetailHeader,
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        public_ipv4: '198.51.100.11',
        public_ipv6: '2001:db8:cafe:11::1',
        publish_ipv6: true,
        wg_ip: '10.250.0.11',
        agent_version: '0.5.0',
        last_core_version: '25.5.1',
        core_running: true,
      },
    },
    hostInfo: defaultHostInfo,
  },
});

export const XrayRunningWithPublishedIPv6 = meta.story({});

export const HAProxyDownTransitIPv6 = meta.story({
  args: {
    detail: {
      ...haproxyDetail,
      node: {
        ...haproxyDetail.node,
        core_type: 'haproxy',
        core_configured: true,
        core_running: false,
        public_ipv4: '198.51.100.12',
        public_ipv6: '2001:db8:dead:beef::12',
        publish_ipv6: false,
        wg_ip: '10.250.0.12',
        agent_version: '0.5.0',
        last_core_version: '2.8.5',
        last_error: 'haproxy service exited unexpectedly (code 1)',
      },
      xray_status: {
        ...haproxyDetail.xray_status,
        xray_up: false,
      },
    },
  },
});

export const AgentOnlyNotConfigured = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        core_type: 'none',
        core_configured: false,
        core_running: false,
        public_ipv6: '',
        publish_ipv6: false,
        agent_version: '0.5.0',
        last_core_version: '',
        last_xray_version: '',
        last_error: '',
      },
      xray_status: {
        ...xrayDetail.xray_status,
        xray_up: false,
        last_xray_version: '',
      },
    },
  },
});

export const ActiveInstallNotice = meta.story({
  render: (args) => (
    <div className="flex flex-col gap-3">
      <NodeDetailNotices
        detail={args.detail}
        showInstallNotice
        coreInstallStatus={{
          job_id: 'inst-story-hdr-1',
          core_type: 'xray',
          state: 'downloading',
          version: 'v25.6.0',
          previous_version: 'v25.5.1',
          progress_pct: 48,
        }}
        onOpenCoreTab={() => {}}
      />
      <NodeDetailHeader {...args} />
    </div>
  ),
});

export const ReverseTunnelConnected = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'edge-reverse-01',
        agent_addr: '',
        wg_ip: '',
        public_ipv4: '203.0.113.41',
        public_ipv6: '',
        publish_ipv6: false,
        connection_mode: 'reverse',
        agent_id: 'agent-edge-reverse-01',
        tunnel: {
          connected: true,
          transport: 'mtls',
          remote_addr: '203.0.113.41:51422',
          connected_at: '2026-12-05T10:00:00Z',
          uptime_sec: 7265,
        },
      },
    },
  },
});

export const ReverseTunnelDisconnected = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'edge-reverse-02',
        agent_addr: '',
        wg_ip: '',
        public_ipv4: '203.0.113.42',
        public_ipv6: '',
        publish_ipv6: false,
        connection_mode: 'reverse',
        agent_id: 'agent-edge-reverse-02',
        last_status: 'down',
        tunnel: {
          connected: false,
          transport: 'wss',
          uptime_sec: 0,
        },
      },
    },
  },
});

export const VisionWithTemplateOverride = meta.story({
  args: {
    detail: {
      ...xrayDetail,
      node: {
        ...xrayDetail.node,
        name: 'exit-us-03',
        client_transport: 'vision',
        transit_transport: 'vision',
        config_mode: 'template',
        public_ipv4: '203.0.113.77',
        public_ipv6: '2001:db8::77',
        publish_ipv6: false,
        wg_ip: '10.250.0.3',
        agent_version: '0.5.0',
        last_core_version: '25.5.1',
        core_running: true,
      },
    },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
});

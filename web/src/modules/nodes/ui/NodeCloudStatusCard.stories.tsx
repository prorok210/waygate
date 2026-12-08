import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_CLOUD_SERVERS, MOCK_SPRINTBOX_SERVERS } from '@/app/mocks/fixturesProviders';
import { NodeCloudStatusCard } from './NodeCloudStatusCard';

const SRV_RUNNING = MOCK_CLOUD_SERVERS[1]![0]!;
const SRV_OFF = MOCK_CLOUD_SERVERS[1]![2]!;
const SB_STOPPED = MOCK_SPRINTBOX_SERVERS[1]!;

const meta = preview.meta({
  title: 'Nodes/NodeCloudStatusCard',
  component: NodeCloudStatusCard,
  args: {
    providerName: 'hetzner-de',
    serverId: SRV_RUNNING.id,
    data: {
      node_id: 1,
      supported: true,
      provider_id: 1,
      provider_name: 'hetzner-de',
      provider_kind: 'hetzner',
      server_id: SRV_RUNNING.id,
      server: SRV_RUNNING,
      ipv4_drift: false,
      ipv6_drift: false,
      node_public_ipv4: SRV_RUNNING.public_ipv4,
      node_public_ipv6: SRV_RUNNING.public_ipv6,
    },
    loading: false,
    fetching: false,
    error: null,
    syncingIp: false,
    onRefresh: fn(),
    onSyncIp: fn(),
  },
});

export const RunningSynced = meta.story({});

export const OffAndIPDrift = meta.story({
  args: {
    serverId: SRV_OFF.id,
    data: {
      node_id: 3,
      supported: true,
      provider_id: 1,
      provider_name: 'hetzner-de',
      provider_kind: 'hetzner',
      server_id: SRV_OFF.id,
      server: SRV_OFF,
      ipv4_drift: true,
      ipv6_drift: true,
      node_public_ipv4: '198.51.100.12',
      node_public_ipv6: '2001:db8::12',
    },
  },
});

export const Loading = meta.story({
  args: {
    data: undefined,
    loading: true,
  },
});

export const ProviderError = meta.story({
  args: {
    data: undefined,
    error: 'Server 100201 was not found in this provider account.',
  },
});

export const MobileNarrow = meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <NodeCloudStatusCard {...args} />
    </div>
  ),
  args: {
    serverId: SRV_OFF.id,
    data: {
      node_id: 3,
      supported: true,
      provider_id: 1,
      provider_name: 'hetzner-de',
      provider_kind: 'hetzner',
      server_id: SRV_OFF.id,
      server: SRV_OFF,
      ipv4_drift: true,
      ipv6_drift: false,
      node_public_ipv4: '198.51.100.12',
      node_public_ipv6: SRV_OFF.public_ipv6,
    },
  },
});

export const SprintboxStoppedBox = meta.story({
  args: {
    providerName: 'sprintbox-1',
    serverId: SB_STOPPED.id,
    data: {
      node_id: 4,
      supported: true,
      provider_id: 3,
      provider_name: 'sprintbox-1',
      provider_kind: 'sprintbox',
      server_id: SB_STOPPED.id,
      server: SB_STOPPED,
      ipv4_drift: false,
      ipv6_drift: false,
      node_public_ipv4: SB_STOPPED.public_ipv4,
      node_public_ipv6: '',
    },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  args: {
    serverId: SRV_OFF.id,
    data: {
      node_id: 3,
      supported: true,
      provider_id: 1,
      provider_name: 'hetzner-de',
      provider_kind: 'hetzner',
      server_id: SRV_OFF.id,
      server: SRV_OFF,
      ipv4_drift: true,
      ipv6_drift: true,
      node_public_ipv4: '198.51.100.12',
      node_public_ipv6: '2001:db8::12',
    },
  },
});

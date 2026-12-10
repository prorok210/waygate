import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { CloudServerDTO } from '@/api/types';
import { MOCK_CLOUD_SERVERS } from '@/app/mocks/fixturesProviders';
import type { BoundServerInfo } from '../model/serverDiscovery';
import { ProviderServerPicker, type ProviderServerPickerProps } from './ProviderServerPicker';

const SAMPLE_SERVERS: CloudServerDTO[] = MOCK_CLOUD_SERVERS[1] ?? [];

const BOUND_SERVERS = new Map<string, BoundServerInfo>([
  ['100201', { nodeId: 1, nodeName: 'core-de-02' }],
  ['100101', { nodeId: 2, nodeName: 'edge-eu-01' }],
]);

const ALL_BOUND_SERVERS = new Map<string, BoundServerInfo>(
  SAMPLE_SERVERS.map((srv, idx) => [srv.id, { nodeId: idx + 1, nodeName: `node-0${idx + 1}` }]),
);

function InteractivePicker(props: ProviderServerPickerProps) {
  const [selectedId, setSelectedId] = useState(props.selectedServerId);
  return (
    <ProviderServerPicker
      {...props}
      selectedServerId={selectedId}
      onSelectServer={(srv) => {
        setSelectedId(srv.id);
        props.onSelectServer(srv);
      }}
      onClearServer={() => {
        setSelectedId('');
        props.onClearServer?.();
      }}
    />
  );
}

const meta = preview.meta({
  title: 'Nodes/ProviderServerPicker',
  component: ProviderServerPicker,
  args: {
    idPrefix: 'story-picker',
    servers: SAMPLE_SERVERS,
    boundServers: BOUND_SERVERS,
    selectedServerId: '100401',
    nodePublicIpv4: '198.51.100.105',
    nodePublicIpv6: '2001:db8::105',
    loading: false,
    refreshing: false,
    error: null,
    fillingIps: false,
    onRefresh: fn(),
    onSelectServer: fn(),
    onClearServer: fn(),
    onFillNodeIps: fn(),
  },
});

export const WithBoundAndFreeServers = meta.story({
  render: (args) => <InteractivePicker {...args} />,
});

export const AllServersBound = meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    boundServers: ALL_BOUND_SERVERS,
    selectedServerId: '',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
});

export const EmptyNodeIPsBehindNAT = meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100401',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
});

export const Loading = meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    loading: true,
  },
});

export const ProviderError = meta.story({
  args: {
    servers: [],
    selectedServerId: '',
    error: 'bad_gateway: failed to list servers from provider',
  },
});

export const EmptyServers = meta.story({
  args: {
    servers: [],
    selectedServerId: '',
  },
});

export const MobileNarrow = meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <InteractivePicker {...args} />
    </div>
  ),
  args: {
    nodePublicIpv4: '',
    nodePublicIpv6: '',
    selectedServerId: '100401',
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100401',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
});

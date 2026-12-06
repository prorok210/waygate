import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { CloudServerDTO } from '@/api/types';
import { MOCK_CLOUD_SERVERS } from '@/app/mocks/fixturesProviders';
import { ProviderServerPicker, type ProviderServerPickerProps } from './ProviderServerPicker';

const SAMPLE_SERVERS: CloudServerDTO[] = MOCK_CLOUD_SERVERS[1] ?? [];

function InteractivePicker(props: ProviderServerPickerProps) {
  const [selectedId, setSelectedId] = useState(props.selectedServerId);
  const [expanded, setExpanded] = useState(props.expanded);
  return (
    <ProviderServerPicker
      {...props}
      expanded={expanded}
      selectedServerId={selectedId}
      onExpand={() => {
        setExpanded(true);
        props.onExpand();
      }}
      onSelectServer={(srv) => {
        setSelectedId(srv.id);
        props.onSelectServer(srv);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'Nodes/ProviderServerPicker',
  component: ProviderServerPicker,
  args: {
    idPrefix: 'story-picker',
    expanded: true,
    servers: SAMPLE_SERVERS,
    selectedServerId: '100201',
    nodePublicIpv4: '192.0.2.10',
    nodePublicIpv6: '2001:db8::10',
    loading: false,
    refreshing: false,
    error: null,
    fillingIps: false,
    onExpand: fn(),
    onRefresh: fn(),
    onSelectServer: fn(),
    onFillNodeIps: fn(),
  },
});

export const CollapsedTrigger = meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    expanded: false,
  },
});

export const MatchedByNodeIP = meta.story({
  render: (args) => <InteractivePicker {...args} />,
});

export const EmptyNodeIPsBehindNAT = meta.story({
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100101',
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
    selectedServerId: '100301',
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractivePicker {...args} />,
  args: {
    selectedServerId: '100201',
    nodePublicIpv4: '',
    nodePublicIpv6: '',
  },
});

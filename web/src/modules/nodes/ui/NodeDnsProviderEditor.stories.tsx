import { useState } from 'react';
import { fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import { MOCK_CLOUDFLARE_ZONES, MOCK_PROVIDERS, MOCK_PROVIDER_CATALOG } from '@/app/mocks/fixturesProviders';
import { NodeDnsProviderEditor, type NodeDnsProviderEditorProps } from './NodeDnsProviderEditor';

const CF_PROVIDER = MOCK_PROVIDERS[1]!;
const CF_DESCRIPTOR = MOCK_PROVIDER_CATALOG.find((d) => d.kind === 'cloudflare')!;

function InteractiveDnsEditor(props: NodeDnsProviderEditorProps) {
  const [entries, setEntries] = useState<Record<string, string>>(props.entries);
  const [publicDomain, setPublicDomain] = useState(props.publicDomain ?? '');
  return (
    <NodeDnsProviderEditor
      {...props}
      entries={entries}
      publicDomain={publicDomain}
      onChange={(next, meta) => {
        setEntries(next);
        if (meta?.fqdn !== undefined) {
          setPublicDomain(meta.fqdn);
        }
        props.onChange(next, meta);
      }}
    />
  );
}

const meta = preview.meta({
  title: 'Nodes/NodeDnsProviderEditor',
  component: NodeDnsProviderEditor,
  args: {
    idPrefix: 'story-dns',
    provider: CF_PROVIDER,
    descriptor: CF_DESCRIPTOR,
    zones: MOCK_CLOUDFLARE_ZONES,
    loadingZones: false,
    refreshingZones: false,
    zonesError: null,
    entries: { zone_id: 'zone-example-001', record_name: 'edge-eu-01.example.com' },
    publicDomain: 'edge-eu-01.example.com',
    nodeNameHint: 'edge-eu-01',
    onRefreshZones: fn(),
    onChange: fn(),
  },
});

export const Default = meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
});

export const ProxiedWithCustomTtl = meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
  args: {
    entries: {
      zone_id: 'zone-example-002',
      record_name: 'de-01.edge.example.com',
      proxied: 'true',
      ttl: '300',
    },
    publicDomain: 'de-01.edge.example.com',
  },
});

export const LoadingZones = meta.story({
  args: {
    zones: [],
    loadingZones: true,
    entries: {},
    publicDomain: '',
  },
});

export const ZonesErrorFallback = meta.story({
  render: (args) => <InteractiveDnsEditor {...args} />,
  args: {
    zones: [],
    zonesError: 'bad_gateway: cloudflare API error HTTP 401: invalid credentials',
    entries: {},
    publicDomain: '',
  },
});

export const MobileNarrow = meta.story({
  render: (args) => (
    <div className="max-w-[345px]">
      <InteractiveDnsEditor {...args} />
    </div>
  ),
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  render: (args) => <InteractiveDnsEditor {...args} />,
});

import { expect, fn, within } from 'storybook/test';
import type { NodeBoundProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MOCK_NODES, MOCK_PROVIDER_CATALOG, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES, MOCK_CLOUD_SERVERS } from '@/app/mocks/fixturesProviders';
import preview from '../../../../.storybook/preview';
import type { UseNodeCloudProviderInfoResult } from '../hooks/useNodeCloudProviderInfo';
import { NodeProvidersCard } from './NodeProvidersCard';

const DESCRIPTOR_BY_KIND = new Map<string, ProviderDescriptorDTO>(
  MOCK_PROVIDER_CATALOG.map((d) => [d.kind, d]),
);

const BOUND_VM_PROVIDER: NodeBoundProviderDTO = {
  id: 1,
  name: 'hetzner-de',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  capabilities: MOCK_PROVIDER_CATALOG[0]!.capabilities,
  meta: { server_id: '42001001', ip_type: 'primary', datacenter: 'fsn1-dc14' },
};

const BOUND_DNS_PROVIDER: NodeBoundProviderDTO = {
  id: 2,
  name: 'cf-example-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token', 'zone_id'],
  capabilities: MOCK_PROVIDER_CATALOG[1]!.capabilities,
  meta: {
    zone_id: 'zone-example-001',
    record_name: 'edge-de-01.example.com',
    proxied: 'false',
    ttl: '60',
  },
};

const COMBINED_DESCRIPTOR: ProviderDescriptorDTO = {
  ...MOCK_PROVIDER_CATALOG[0]!,
  kind: 'combined_cloud_dns',
  display_name: 'Combined Cloud & DNS',
  category: 'vm',
  capabilities: {
    ...MOCK_PROVIDER_CATALOG[0]!.capabilities,
    can_manage_dns: true,
    can_discover_servers: false,
  },
};

DESCRIPTOR_BY_KIND.set(COMBINED_DESCRIPTOR.kind, COMBINED_DESCRIPTOR);

const COMBINED_PROVIDER: NodeBoundProviderDTO = {
  id: 12,
  name: 'cloud-all-in-one',
  kind: 'combined_cloud_dns',
  category: 'vm',
  configured_keys: ['api_token', 'zone_id'],
  capabilities: COMBINED_DESCRIPTOR.capabilities,
  meta: {
    server_id: 'srv-combined-01',
    zone_id: 'zone-example-001',
    record_name: 'edge-combined.example.com',
  },
};

const CLOUD_INFO_READY: UseNodeCloudProviderInfoResult = {
  enabled: true,
  serverId: '42001001',
  providerName: 'hetzner-de',
  data: {
    node_id: 1,
    supported: true,
    provider_id: 1,
    provider_name: 'hetzner-de',
    provider_kind: 'hetzner',
    server_id: '42001001',
    server: MOCK_CLOUD_SERVERS[1]![0]!,
    ipv4_drift: false,
    ipv6_drift: false,
  },
  isLoading: false,
  isFetching: false,
  error: null,
  isSyncingIp: false,
  refresh: fn(),
  syncIpFromProvider: fn(),
};

const BASE_NODE = {
  ...MOCK_NODES[0]!,
  ip_provider_id: 1,
  dns_provider_id: 2,
  ip_provider_meta: BOUND_VM_PROVIDER.meta,
  dns_provider_meta: BOUND_DNS_PROVIDER.meta,
};

const meta = preview.meta({
  title: 'Nodes/NodeProvidersCard',
  component: NodeProvidersCard,
  parameters: { layout: 'padded' },
  args: {
    node: BASE_NODE,
    boundIpProvider: BOUND_VM_PROVIDER,
    boundDnsProvider: BOUND_DNS_PROVIDER,
    cloudInfo: CLOUD_INFO_READY,
    editing: false,
    saving: false,
    allProviders: MOCK_PROVIDERS,
    descriptorByKind: DESCRIPTOR_BY_KIND,
    ipProviderId: '1',
    dnsProviderId: '2',
    ipMeta: BOUND_VM_PROVIDER.meta,
    dnsMeta: BOUND_DNS_PROVIDER.meta,
    selectedIpProvider: MOCK_PROVIDERS[0],
    selectedDnsProvider: MOCK_PROVIDERS[1],
    selectedIpDescriptor: MOCK_PROVIDER_CATALOG[0],
    selectedDnsDescriptor: MOCK_PROVIDER_CATALOG[1],
    serverDiscovery: {
      supported: true,
      servers: MOCK_CLOUD_SERVERS[1]!,
      isLoading: false,
      isFetching: false,
      error: null,
      refresh: fn(),
      onSelectServer: fn(),
    },
    dnsZones: {
      supported: true,
      zones: MOCK_CLOUDFLARE_ZONES,
      isLoading: false,
      isFetching: false,
      error: null,
      refresh: fn(),
    },
    onStartEdit: fn(),
    onCancelEdit: fn(),
    onSave: fn(),
    onIpProviderChange: fn(),
    onDnsProviderChange: fn(),
    onIpMetaChange: fn(),
    onDnsMetaChange: fn(),
  },
});

export const MixedVmAndDnsWithZoneNames = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-cloud-status-card')).toBeVisible();
    const dnsStrip = canvas.getByTestId('bound-provider-meta-2');
    await expect(dnsStrip).toBeVisible();
    await expect(dnsStrip).toHaveTextContent('Zone ID:');
    await expect(dnsStrip).toHaveTextContent('example.com');
    await expect(dnsStrip).toHaveTextContent('(zone-example-001)');
    await expect(dnsStrip.textContent).not.toContain('zone_id');
  },
});

export const DnsWithoutZonesAndEmptyMeta = meta.story({
  args: {
    node: {
      ...BASE_NODE,
      ip_provider_id: null,
      ip_provider_meta: {},
      dns_provider_meta: {},
    },
    boundIpProvider: null,
    boundDnsProvider: { ...BOUND_DNS_PROVIDER, meta: {} },
    cloudInfo: undefined,
    dnsZones: {
      supported: true,
      zones: [],
      isLoading: false,
      isFetching: false,
      error: null,
      refresh: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const strip = canvas.getByTestId('bound-provider-meta-2');
    await expect(strip).toBeVisible();
    await expect(strip).toHaveTextContent('No metadata configured');
  },
});

export const CombinedSingleProvider = meta.story({
  args: {
    node: {
      ...BASE_NODE,
      ip_provider_id: 12,
      dns_provider_id: 12,
      ip_provider_meta: { server_id: 'srv-combined-01' },
      dns_provider_meta: {
        zone_id: 'zone-example-001',
        record_name: 'edge-combined.example.com',
      },
    },
    boundIpProvider: COMBINED_PROVIDER,
    boundDnsProvider: COMBINED_PROVIDER,
    cloudInfo: undefined,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const strip = canvas.getByTestId('bound-provider-meta-12');
    await expect(strip).toHaveTextContent('Server ID:');
    await expect(strip).toHaveTextContent('srv-combined-01');
    await expect(strip).toHaveTextContent('Zone ID:');
    await expect(strip).toHaveTextContent('example.com');
  },
});

export const LongMetaMobileViewport = meta.story({
  args: {
    node: {
      ...BASE_NODE,
      dns_provider_meta: {
        zone_id: 'zone-example-verylongidentifier-0123456789abcdef',
        zone_name: 'very-long-delegated-subdomain.region-eu-central.example.com',
        record_name:
          'ingress-relay-node-primary-01.very-long-delegated-subdomain.region-eu-central.example.com',
        proxied: 'false',
        ttl: '300',
        failover_pool_id: 'pool-eu-central-primary-redundant-set-01',
      },
    },
  },
  parameters: {
    viewport: {
      options: {
        mobile390: {
          name: 'Mobile 390×844',
          styles: { width: '390px', height: '844px' },
          type: 'mobile',
        },
      },
    },
  },
  globals: {
    viewport: { value: 'mobile390', isRotated: false },
  },
});

export const RussianLocale = meta.story({
  globals: {
    locale: 'ru',
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const dnsStrip = canvas.getByTestId('bound-provider-meta-2');
    await expect(dnsStrip).toHaveTextContent('ID зоны:');
    await expect(dnsStrip).toHaveTextContent('example.com');
    await expect(dnsStrip).toHaveTextContent('TTL (сек):');
  },
});

const SAMPLE_DNS_PREVIEW = {
  domain: 'edge-de-01.example.com',
  zoneId: 'zone-example-001',
  ipv4: '198.51.100.10',
  ipv6: '2001:db8::10',
  ipv6Skipped: false,
  ttl: '60',
  proxied: false,
  records: [
    { type: 'A' as const, name: 'edge-de-01.example.com', content: '198.51.100.10' },
    { type: 'AAAA' as const, name: 'edge-de-01.example.com', content: '2001:db8::10' },
  ],
  ready: true,
  disabledReasonKey: null,
};

export const DnsSyncResultBanner = meta.story({
  args: {
    boundDnsProvider: {
      ...BOUND_DNS_PROVIDER,
      capabilities: DESCRIPTOR_BY_KIND.get('cloudflare')!.capabilities,
    },
    dnsSync: {
      preview: SAMPLE_DNS_PREVIEW,
      dialogOpen: false,
      isPending: false,
      lastResult: {
        ok: true,
        node_id: 1,
        provider_id: 2,
        provider_name: 'cf-example-dns',
        provider_kind: 'cloudflare',
        domain: 'edge-de-01.example.com',
        zone_id: 'zone-example-001',
        changes: [
          {
            type: 'A',
            name: 'edge-de-01.example.com',
            action: 'updated',
            zone_id: 'zone-example-001',
            record_id: 'rec-a-1',
            previous_content: '192.0.2.99',
            content: '198.51.100.10',
            ttl: 60,
            proxied: false,
          },
          {
            type: 'AAAA',
            name: 'edge-de-01.example.com',
            action: 'unchanged',
            zone_id: 'zone-example-001',
            record_id: 'rec-aaaa-1',
            content: '2001:db8::10',
            ttl: 60,
            proxied: false,
          },
        ],
      },
      lastError: null,
      syncOnSave: false,
      onSyncOnSaveChange: fn(),
      onOpenDialog: fn(),
      onDialogOpenChange: fn(),
      onConfirmSync: fn(),
      onDismissResult: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-sync-dns-btn')).toBeEnabled();
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('192.0.2.99 → 198.51.100.10');
  },
});

export const DnsSyncErrorAndDisabled = meta.story({
  args: {
    boundDnsProvider: {
      ...BOUND_DNS_PROVIDER,
      capabilities: DESCRIPTOR_BY_KIND.get('cloudflare')!.capabilities,
    },
    dnsSync: {
      preview: { ...SAMPLE_DNS_PREVIEW, ready: false, disabledReasonKey: 'missingIp' },
      disabledReason: 'Set a public IPv4 (or published IPv6) address to sync DNS.',
      dialogOpen: false,
      isPending: false,
      lastResult: null,
      lastError: 'cloudflare API error HTTP 502: upstream timeout',
      syncOnSave: false,
      onSyncOnSaveChange: fn(),
      onOpenDialog: fn(),
      onDialogOpenChange: fn(),
      onConfirmSync: fn(),
      onDismissResult: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByTestId('node-sync-dns-btn')).toBeDisabled();
    await expect(canvas.getByTestId('node-dns-sync-result')).toHaveTextContent('upstream timeout');
  },
});

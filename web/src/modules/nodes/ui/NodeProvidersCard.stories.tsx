import { expect, fn, within } from 'storybook/test';
import type { NodeBoundProviderDTO, ProviderDescriptorDTO } from '@/api/types';
import { MOCK_NODES, MOCK_PROVIDER_CATALOG, MOCK_PROVIDERS } from '@/app/mocks/fixtures';
import { MOCK_CLOUDFLARE_ZONES } from '@/app/mocks/fixturesProviders';
import preview from '../../../../.storybook/preview';
import { NodeProvidersCard } from './NodeProvidersCard';

const DESCRIPTOR_BY_KIND = new Map<string, ProviderDescriptorDTO>(
  MOCK_PROVIDER_CATALOG.map((d) => [d.kind, d]),
);

const CLOUDFLARE_DESC = DESCRIPTOR_BY_KIND.get('cloudflare')!;

const BOUND_DNS_PROVIDER: NodeBoundProviderDTO = {
  id: 2,
  name: 'cf-example-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token', 'zone_id'],
  capabilities: CLOUDFLARE_DESC.capabilities,
  meta: {
    zone_id: 'zone-example-001',
    record_name: 'edge-de-01.example.com',
    proxied: 'false',
    ttl: '60',
  },
};

const BASE_NODE = {
  ...MOCK_NODES[0]!,
  dns_provider_id: 2,
  dns_provider_meta: BOUND_DNS_PROVIDER.meta,
};

const meta = preview.meta({
  title: 'Nodes/NodeProvidersCard',
  component: NodeProvidersCard,
  parameters: { layout: 'padded' },
  args: {
    node: BASE_NODE,
    boundDnsProvider: BOUND_DNS_PROVIDER,
    editing: false,
    saving: false,
    allProviders: MOCK_PROVIDERS,
    descriptorByKind: DESCRIPTOR_BY_KIND,
    dnsProviderId: '2',
    dnsMeta: BOUND_DNS_PROVIDER.meta,
    selectedDnsProvider: MOCK_PROVIDERS[0],
    selectedDnsDescriptor: CLOUDFLARE_DESC,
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
    onDnsProviderChange: fn(),
    onDnsMetaChange: fn(),
  },
});

export const BoundCloudflareDnsWithZoneNames = meta.story({
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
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
      dns_provider_meta: {},
    },
    boundDnsProvider: { ...BOUND_DNS_PROVIDER, meta: {} },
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

export const UnboundDnsProvider = meta.story({
  args: {
    node: {
      ...BASE_NODE,
      dns_provider_id: null,
      dns_provider_meta: {},
    },
    boundDnsProvider: null,
    dnsProviderId: '',
    dnsMeta: {},
    selectedDnsProvider: undefined,
    selectedDnsDescriptor: undefined,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText('No DNS provider bound to this node yet.')).toBeVisible();
    await expect(canvas.getByRole('button', { name: 'Bind DNS provider' })).toBeVisible();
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

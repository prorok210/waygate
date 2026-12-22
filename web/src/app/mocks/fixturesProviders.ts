import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';

export const MOCK_CLOUDFLARE_ZONES: ProviderZoneDTO[] = [
  { id: 'zone-example-001', name: 'example.com', status: 'active' },
  { id: 'zone-example-002', name: 'edge.example.com', status: 'active' },
  { id: 'zone-example-003', name: 'vpn.example.com', status: 'active' },
];

export const MOCK_PROVIDER_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    category: 'dns',
    source: 'builtin',
    description: 'Cloudflare API v4 A/AAAA record updates and ACME DNS-01 TXT management.',
    capabilities: {
      can_manage_dns: true,
      can_manage_txt: true,
    },
    fields: [
      {
        key: 'api_token',
        label: 'API Token',
        type: 'password',
        required: true,
        secret: true,
        placeholder: 'example-dns-token',
      },
      {
        key: 'zone_id',
        label: 'Default Zone ID',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'zone-example-001',
      },
      {
        key: 'base_url',
        label: 'API Base URL',
        type: 'text',
        required: false,
        secret: false,
        advanced: true,
        placeholder: 'https://api.cloudflare.com/client/v4',
      },
    ],
    node_fields: [
      {
        key: 'record_name',
        label: 'Record Name',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'edge-1.example.com',
      },
      {
        key: 'zone_id',
        label: 'Zone ID',
        type: 'text',
        required: false,
        secret: false,
        placeholder: 'zone-example-001',
      },
      {
        key: 'proxied',
        label: 'Proxied',
        type: 'select',
        required: false,
        secret: false,
        advanced: true,
        placeholder: 'false',
        options: ['false', 'true'],
      },
      {
        key: 'ttl',
        label: 'TTL (seconds)',
        type: 'text',
        required: false,
        secret: false,
        advanced: true,
        placeholder: '120',
      },
    ],
  },
];

export const MOCK_PROVIDERS: ProviderDTO[] = [
  {
    id: 2,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token', 'zone_id'],
    public_config: { zone_id: 'zone-example-001' },
    last_test_ok: null,
    last_test_at: null,
    last_test_detail: '',
    created_at: '2026-11-10T08:15:00Z',
    updated_at: '2026-12-01T12:05:00Z',
  },
];

import type { ProviderDescriptorDTO, ProviderDTO } from '../../../api/types';

export const SAMPLE_CATALOG: ProviderDescriptorDTO[] = [
  {
    kind: 'hetzner',
    display_name: 'Hetzner Cloud',
    category: 'vm',
    source: 'builtin',
    description: 'Hetzner Cloud REST API v1 Primary and Floating IP allocation.',
    capabilities: {
      can_allocate_ip: true,
      can_manage_dns: false,
      can_reboot_server: true,
      can_rotate_ip: true,
      requires_manual_ip: false,
      rotation_flow: ['poweroff', 'create_primary_ip', 'poweron'],
    },
    fields: [
      { key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true },
      {
        key: 'ip_mode',
        label: 'IP Mode',
        type: 'select',
        required: true,
        secret: false,
        options: ['primary', 'floating'],
      },
    ],
  },
  {
    kind: 'cloudflare',
    display_name: 'Cloudflare DNS',
    category: 'dns',
    source: 'builtin',
    description: 'Cloudflare DNS A/AAAA record management.',
    capabilities: {
      can_allocate_ip: false,
      can_manage_dns: true,
      can_reboot_server: false,
      can_rotate_ip: false,
      requires_manual_ip: false,
    },
    fields: [{ key: 'api_token', label: 'API Token', type: 'password', required: true, secret: true }],
  },
];

export const SAMPLE_PROVIDERS: ProviderDTO[] = [
  {
    id: 1,
    name: 'hetzner-main',
    kind: 'hetzner',
    category: 'vm',
    configured_keys: ['api_token', 'ip_mode'],
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 2,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token'],
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

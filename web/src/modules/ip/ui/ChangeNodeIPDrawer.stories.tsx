import { expect, fn } from 'storybook/test';
import preview from '../../../../.storybook/preview';
import type { NodeBoundProviderDTO, NodeDTO, ProviderDTO } from '@/api/types';
import { ChangeNodeIPDrawer } from './ChangeNodeIPDrawer';

const SAMPLE_NODE: NodeDTO = {
  id: 1,
  name: 'core-de-02',
  agent_addr: '10.250.0.10:9223',
  public_ipv4: '192.0.2.10',
  public_ipv6: '2001:db8::10',
  public_domain: 'core-de-02.example.com',
  publish_ipv6: true,
  wg_ip: '10.250.0.10',
  enabled: true,
  behind_sni_mux: false,
  exit_sni_mux: false,
  client_transport: 'xhttp',
  direct_port: 8443,
  cover_tls_port: 9443,
  transit_port: 8444,
  transit_transport: 'xhttp',
  host_label_base: 'DE',
  reality_mode: 'self_steal',
  reality_dest: 'example.com:443',
  reality_public_key: 'pk-example',
  reality_short_id: '01234567',
  reality_sni: 'cdn.example.com',
  core_type: 'xray',
  core_configured: true,
  core_running: true,
  ip_provider_id: 5,
  dns_provider_id: 8,
  ip_provider_meta: { server_id: '100201', ip_type: 'primary' },
  dns_provider_meta: { record_name: 'core-de-02.example.com' },
  last_config_hash: '7b4e9c10',
  last_error: '',
  last_seen_at: '2026-12-02T14:58:00Z',
  last_xray_version: '25.5.1',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-02T14:58:00Z',
};

const HETZNER_PRIMARY_PROVIDER: NodeBoundProviderDTO = {
  id: 5,
  name: 'hetzner-eu',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  capabilities: {
    can_allocate_ip: true,
    can_manage_dns: false,
    can_reboot_server: true,
    can_rotate_ip: true,
    can_discover_servers: true,
    requires_manual_ip: false,
    rotation_flow: [
      'Power off server',
      'Unassign old Primary IP',
      'Delete old Primary IP',
      'Create new Primary IP',
      'Assign new Primary IP',
      'Power on server',
    ],
  },
  meta: { server_id: '100201', ip_type: 'primary' },
};

const PLUGIN_ALLOC_PROVIDER: NodeBoundProviderDTO = {
  id: 6,
  name: 'example-vm-alloc',
  kind: 'example-vm',
  category: 'vm',
  configured_keys: ['api_token'],
  capabilities: {
    can_allocate_ip: true,
    can_manage_dns: false,
    can_reboot_server: true,
    can_rotate_ip: false,
    can_discover_servers: true,
    requires_manual_ip: false,
  },
  meta: {},
};

const CLOUDFLARE_DNS: NodeBoundProviderDTO = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  capabilities: {
    can_allocate_ip: false,
    can_manage_dns: true,
    can_reboot_server: false,
    can_rotate_ip: false,
    can_discover_servers: false,
    requires_manual_ip: false,
  },
  meta: { record_name: 'core-de-02.example.com' },
};

const DNS_PROVIDERS: ProviderDTO[] = [
  {
    id: 8,
    name: 'cf-dns',
    kind: 'cloudflare',
    category: 'dns',
    configured_keys: ['api_token'],
    public_config: {},
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const meta = preview.meta({
  title: 'IP/ChangeNodeIPDrawer',
  component: ChangeNodeIPDrawer,
  args: {
    open: true,
    onOpenChange: fn(),
    node: SAMPLE_NODE,
    ipProvider: HETZNER_PRIMARY_PROVIDER,
    dnsProvider: CLOUDFLARE_DNS,
    dnsProviders: DNS_PROVIDERS,
    onQuickRotate: fn(async (family) => ({
      ok: true,
      node_id: 1,
      family,
      old_ip: '192.0.2.10',
      new_ip: '203.0.113.99',
      dns_updated: true,
      dns_domain: 'core-de-02.example.com',
      reconciled: true,
      steps_completed: ['allocate', 'assign', 'dns', 'reconcile'],
      node: { ...SAMPLE_NODE, public_ipv4: '203.0.113.99' },
    })),
    onPlanned: fn(),
    onQuickRotated: fn(),
  },
});

export const ProviderAutoRotate = meta.story({
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('Power off server');
    await expect(body.textContent).toContain('core-de-02.example.com');
  },
});

export const ProviderStagedAllocate = meta.story({
  args: {
    ipProvider: PLUGIN_ALLOC_PROVIDER,
  },
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('example-vm-alloc');
    await expect(body.textContent).toContain('Allocate new IPv4 via provider');
  },
});

export const ManualStagedOnly = meta.story({
  args: {
    ipProvider: null,
  },
  play: async ({ canvasElement }) => {
    const body = canvasElement.ownerDocument.body;
    await expect(body.textContent).toContain('New IPv4');
    await expect(body.textContent).not.toContain('Via Provider (Auto)');
  },
});

export const RussianLocale = meta.story({
  globals: { locale: 'ru' },
});

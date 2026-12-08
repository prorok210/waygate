import { describe, expect, it } from 'vitest';
import type { NodeBoundProviderDTO, NodeDTO } from '@/api/types';
import {
  buildChangeNodeIPPlanPayload,
  createChangeNodeIPDefaultValues,
  createChangeNodeIPSchema,
  resolveProviderStrategy,
} from './ipForm.schema';

const BASE_NODE: NodeDTO = {
  id: 3,
  name: 'exit-us-03',
  agent_addr: '10.250.0.13:9223',
  behind_sni_mux: false,
  exit_sni_mux: false,
  core_type: 'xray',
  config_mode: 'managed',
  direct_port: 8443,
  cover_tls_port: 9443,
  transit_port: 8444,
  transit_transport: 'xhttp',
  public_ipv4: '203.0.113.77',
  public_ipv6: '',
  publish_ipv6: false,
  public_domain: 'exit-us-03.example.com',
  wg_ip: '10.250.0.13',
  host_label_base: 'US',
  reality_mode: 'self_steal',
  reality_public_key: 'pk',
  reality_short_id: '01234567',
  reality_sni: 'exit-us-03.example.com',
  reality_dest: 'example.com:443',
  client_transport: 'xhttp',
  ip_provider_id: 5,
  ip_provider_meta: {},
  dns_provider_id: 8,
  dns_provider_meta: { record_name: 'cdn.exit-us-03.example.com' },
  enabled: true,
  last_seen_at: '2026-12-01T00:00:00Z',
  last_error: '',
  last_config_hash: 'abc123',
  last_xray_version: '25.5.1',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

const QUICK_PROVIDER: NodeBoundProviderDTO = {
  id: 5,
  name: 'hetzner-eu',
  kind: 'hetzner',
  category: 'vm',
  configured_keys: ['api_token'],
  meta: {},
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: true,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
};

const ALLOC_ONLY_PROVIDER: NodeBoundProviderDTO = {
  ...QUICK_PROVIDER,
  id: 6,
  name: 'example-vm-alloc',
  kind: 'example-vm',
  capabilities: {
    can_allocate_ip: true,
    can_rotate_ip: false,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: false,
  },
};

const SPRINTBOX_PROVIDER: NodeBoundProviderDTO = {
  ...QUICK_PROVIDER,
  id: 7,
  name: 'sprintbox-ru',
  kind: 'sprintbox',
  configured_keys: ['auth_key', 'auth_login'],
  capabilities: {
    can_allocate_ip: false,
    can_rotate_ip: false,
    can_reboot_server: true,
    can_discover_servers: true,
    can_manage_dns: false,
    requires_manual_ip: true,
  },
};

const DNS_PROVIDER: NodeBoundProviderDTO = {
  id: 8,
  name: 'cf-dns',
  kind: 'cloudflare',
  category: 'dns',
  configured_keys: ['api_token'],
  meta: {},
  capabilities: {
    can_allocate_ip: false,
    can_rotate_ip: false,
    can_reboot_server: false,
    can_discover_servers: false,
    can_manage_dns: true,
    requires_manual_ip: false,
  },
};

describe('ipForm.schema (unified ChangeNodeIPDrawer)', () => {
  it('resolves provider strategy and auto-fills DNS provider + record_name/domain defaults', () => {
    expect(resolveProviderStrategy(QUICK_PROVIDER)).toBe('quick_rotate');
    expect(resolveProviderStrategy(ALLOC_ONLY_PROVIDER)).toBe('staged_allocate');
    expect(resolveProviderStrategy(SPRINTBOX_PROVIDER)).toBe('none');
    expect(resolveProviderStrategy(null)).toBe('none');

    const quickDefaults = createChangeNodeIPDefaultValues({
      node: BASE_NODE,
      ipProvider: QUICK_PROVIDER,
      dnsProvider: DNS_PROVIDER,
    });
    expect(quickDefaults).toEqual({
      mode: 'provider',
      family: 'ipv4',
      dnsProviderId: '8',
      domain: 'cdn.exit-us-03.example.com',
      allocateIpv4: false,
      allocateIpv6: false,
      newIpv4: '',
      newIpv6: '',
    });

    const manualDefaults = createChangeNodeIPDefaultValues({
      node: { ...BASE_NODE, dns_provider_meta: {}, dns_provider_id: null },
      ipProvider: null,
      dnsProvider: null,
    });
    expect(manualDefaults.mode).toBe('manual');
    expect(manualDefaults.domain).toBe('exit-us-03.example.com');
    expect(manualDefaults.dnsProviderId).toBe('');
  });

  it('validates staged_allocate mode targets and builds allocate plan payload', () => {
    const schema = createChangeNodeIPSchema('staged_allocate');
    const missing = schema.safeParse({
      ...createChangeNodeIPDefaultValues({
        node: BASE_NODE,
        ipProvider: ALLOC_ONLY_PROVIDER,
        dnsProvider: DNS_PROVIDER,
      }),
      allocateIpv4: false,
      allocateIpv6: false,
    });
    expect(missing.success).toBe(false);
    if (!missing.success) {
      expect(missing.error.issues[0]?.message).toBe('valAllocateTargetRequired');
    }

    const valid = schema.safeParse({
      ...createChangeNodeIPDefaultValues({
        node: BASE_NODE,
        ipProvider: ALLOC_ONLY_PROVIDER,
        dnsProvider: DNS_PROVIDER,
      }),
      allocateIpv4: true,
      allocateIpv6: true,
    });
    expect(valid.success).toBe(true);
    if (valid.success) {
      expect(buildChangeNodeIPPlanPayload(3, 6, valid.data)).toEqual({
        node_id: 3,
        provider_id: 6,
        dns_provider_id: 8,
        domain: 'cdn.exit-us-03.example.com',
        allocate_ipv4: true,
        allocate_ipv6: true,
      });
    }
  });

  it('validates manual IPv4/IPv6 syntax and omits provider_id (no manual provider)', () => {
    const schema = createChangeNodeIPSchema('none');
    const base = createChangeNodeIPDefaultValues({
      node: BASE_NODE,
      ipProvider: null,
      dnsProvider: DNS_PROVIDER,
    });

    const empty = schema.safeParse(base);
    expect(empty.success).toBe(false);
    if (!empty.success) {
      expect(empty.error.issues[0]?.message).toBe('valManualTargetRequired');
    }

    const badIps = schema.safeParse({
      ...base,
      newIpv4: '999.0.0.1',
      newIpv6: 'not-an-ipv6',
    });
    expect(badIps.success).toBe(false);
    if (!badIps.success) {
      expect(badIps.error.issues).toEqual([
        expect.objectContaining({ path: ['newIpv4'], message: 'valInvalidIpv4' }),
        expect.objectContaining({ path: ['newIpv6'], message: 'valInvalidIpv6' }),
      ]);
    }

    const valid = schema.safeParse({
      ...base,
      newIpv4: ' 203.0.113.109 ',
      newIpv6: ' 2001:db8:20::109 ',
    });
    expect(valid.success).toBe(true);
    if (valid.success) {
      const payload = buildChangeNodeIPPlanPayload(3, 7, valid.data);
      expect(payload).toEqual({
        node_id: 3,
        dns_provider_id: 8,
        domain: 'cdn.exit-us-03.example.com',
        new_ipv4: '203.0.113.109',
        new_ipv6: '2001:db8:20::109',
      });
      expect(payload).not.toHaveProperty('provider_id');
    }
  });
});

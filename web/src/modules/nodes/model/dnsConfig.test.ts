import { describe, expect, it } from 'vitest';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import {
  composeFqdnForZone,
  findMatchingZoneForDomain,
  parseProxiedFlag,
  providerSupportsZoneListing,
  resolveEffectiveDnsZoneId,
  splitRecordNameForZone,
} from './dnsConfig';

const ZONES: ProviderZoneDTO[] = [
  { id: 'z-root', name: 'example.com', status: 'active' },
  { id: 'z-edge', name: 'edge.example.com', status: 'active' },
  { id: 'z-vpn', name: 'vpn.example.com', status: 'active' },
];

describe('dnsConfig', () => {
  it('splits record names against a zone cleanly', () => {
    expect(splitRecordNameForZone('eu-01.example.com', 'example.com')).toEqual({
      subdomain: 'eu-01',
      matchesZone: true,
    });
    expect(splitRecordNameForZone('example.com', 'example.com')).toEqual({
      subdomain: '',
      matchesZone: true,
    });
    expect(splitRecordNameForZone('eu-01.other.org', 'example.com')).toEqual({
      subdomain: '',
      matchesZone: false,
    });
  });

  it('composes FQDN from subdomain and normalizes @ or pasted full FQDN', () => {
    expect(composeFqdnForZone('eu-01', 'example.com')).toBe('eu-01.example.com');
    expect(composeFqdnForZone('', 'example.com')).toBe('example.com');
    expect(composeFqdnForZone('@', 'example.com')).toBe('example.com');
    expect(composeFqdnForZone('eu-01.example.com', 'example.com')).toBe('eu-01.example.com');
    expect(composeFqdnForZone('example.com', 'example.com')).toBe('example.com');
  });

  it('matches the longest applicable DNS zone for a domain', () => {
    expect(findMatchingZoneForDomain('de-1.edge.example.com', ZONES)?.id).toBe('z-edge');
    expect(findMatchingZoneForDomain('de-1.example.com', ZONES)?.id).toBe('z-root');
    expect(findMatchingZoneForDomain('vpn.example.com', ZONES)?.id).toBe('z-vpn');
    expect(findMatchingZoneForDomain('unrelated.net', ZONES)).toBeNull();
  });

  it('resolves effective DNS zone ID by priority: explicit -> domain match -> provider default -> sole zone', () => {
    expect(
      resolveEffectiveDnsZoneId({
        metaZoneId: 'z-vpn',
        providerDefaultZoneId: 'z-root',
        publicDomain: 'de-1.edge.example.com',
        zones: ZONES,
      }),
    ).toBe('z-vpn');

    expect(
      resolveEffectiveDnsZoneId({
        providerDefaultZoneId: 'z-root',
        publicDomain: 'de-1.edge.example.com',
        zones: ZONES,
      }),
    ).toBe('z-edge');

    expect(
      resolveEffectiveDnsZoneId({
        providerDefaultZoneId: 'z-root',
        publicDomain: '',
        zones: ZONES,
      }),
    ).toBe('z-root');

    expect(
      resolveEffectiveDnsZoneId({
        zones: [{ id: 'z-only', name: 'only.example.com', status: 'active' }],
      }),
    ).toBe('z-only');
  });

  it('parses proxied flag safely', () => {
    expect(parseProxiedFlag('true')).toBe(true);
    expect(parseProxiedFlag('TRUE')).toBe(true);
    expect(parseProxiedFlag('false')).toBe(false);
    expect(parseProxiedFlag('')).toBe(false);
    expect(parseProxiedFlag(undefined)).toBe(false);
  });

  it('determines DNS zone listing support strictly by descriptor capabilities rather than provider category', () => {
    const provider: ProviderDTO = {
      id: 9,
      name: 'multi-cloud',
      kind: 'custom-multi',
      category: 'vm',
      configured_keys: [],
      public_config: {},
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };
    const withDnsCap: ProviderDescriptorDTO = {
      kind: 'custom-multi',
      display_name: 'Multi Cloud',
      category: 'vm',
      source: 'plugin',
      description: 'Supports both VM and DNS',
      capabilities: {
        can_allocate_ip: true,
        can_manage_dns: true,
        can_reboot_server: true,
        can_rotate_ip: false,
        can_discover_servers: true,
        requires_manual_ip: false,
      },
      fields: [],
      node_fields: [],
    };
    expect(providerSupportsZoneListing(provider, withDnsCap)).toBe(true);
    expect(
      providerSupportsZoneListing(provider, {
        ...withDnsCap,
        capabilities: { ...withDnsCap.capabilities, can_manage_dns: false },
      }),
    ).toBe(false);
  });
});

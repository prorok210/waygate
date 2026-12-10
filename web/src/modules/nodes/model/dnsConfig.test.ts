import { describe, expect, it } from 'vitest';
import type { ProviderDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import {
  applyDnsZoneSelection,
  composeFqdnForZone,
  findMatchingZoneForDomain,
  parseProxiedFlag,
  providerSupportsDnsProxy,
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
    expect(splitRecordNameForZone('eu-01.example.org', 'example.com')).toEqual({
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
    expect(findMatchingZoneForDomain('unrelated.example.net', ZONES)).toBeNull();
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

  it('determines DNS zone listing and proxy support from provider descriptor capabilities/fields', () => {
    const provider: ProviderDTO = {
      id: 9,
      name: 'custom-dns-prod',
      kind: 'custom-dns',
      category: 'dns',
      configured_keys: [],
      public_config: {},
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    };
    const withDnsCap: ProviderDescriptorDTO = {
      kind: 'custom-dns',
      display_name: 'Custom DNS',
      category: 'dns',
      source: 'plugin',
      description: 'Custom DNS plugin',
      capabilities: {
        can_allocate_ip: false,
        can_manage_dns: true,
        can_reboot_server: false,
        can_rotate_ip: false,
        can_discover_servers: false,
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
    expect(providerSupportsDnsProxy(provider, withDnsCap)).toBe(false);
    expect(
      providerSupportsDnsProxy(provider, {
        ...withDnsCap,
        node_fields: [
          {
            key: 'proxied',
            label: 'Proxied',
            type: 'select',
            required: false,
            secret: false,
            options: ['false', 'true'],
          },
        ],
      }),
    ).toBe(true);
    expect(providerSupportsDnsProxy({ ...provider, kind: 'cloudflare' }, undefined)).toBe(true);
  });

  it('updates apex record_name and fqdn when switching DNS zones with inherited effectiveRecordName', () => {
    const res = applyDnsZoneSelection({
      entries: {},
      nextZoneId: 'z-vpn',
      zones: ZONES,
      currentSubdomain: '',
      effectiveRecordName: 'example.com',
    });
    expect(res).toEqual({
      entries: { zone_id: 'z-vpn', record_name: 'vpn.example.com' },
      fqdn: 'vpn.example.com',
    });
  });
});

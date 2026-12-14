import { describe, expect, it } from 'vitest';
import type { ProviderCapabilitiesDTO, ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import { type TranslateFn, translate } from '@/i18n';
import { humanizeMetaKey, resolveMetaFieldLabel, resolveProviderMetaDisplayItems } from '../index';

const DNS_CAPABILITIES: ProviderCapabilitiesDTO = {
  can_allocate_ip: false,
  can_discover_servers: false,
  can_manage_dns: true,
  can_reboot_server: false,
  can_rotate_ip: false,
  requires_manual_ip: false,
};

const CLOUDFLARE_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'cloudflare',
  display_name: 'Cloudflare',
  description: 'DNS provider',
  category: 'dns',
  source: 'builtin',
  capabilities: DNS_CAPABILITIES,
  fields: [],
  node_fields: [
    { key: 'zone_id', label: 'Zone ID', type: 'text', required: false, secret: false },
    { key: 'proxied', label: 'Proxied', type: 'select', required: false, secret: false },
    { key: 'ttl', label: 'TTL (seconds)', type: 'text', required: false, secret: false },
  ],
};

const CUSTOM_PLUGIN_DESCRIPTOR: ProviderDescriptorDTO = {
  kind: 'custom_dns',
  display_name: 'Custom DNS',
  description: 'Plugin DNS',
  category: 'dns',
  source: 'plugin',
  capabilities: DNS_CAPABILITIES,
  fields: [{ key: 'account_region', label: 'Account Region', type: 'text', required: false, secret: false }],
  node_fields: [
    { key: 'dns_pool_id', label: 'DNS Pool Identifier', type: 'text', required: false, secret: false },
  ],
};

const SAMPLE_ZONES: ProviderZoneDTO[] = [
  { id: 'zone-example-001', name: 'example.com', status: 'active' },
  { id: 'zone-example-002', name: 'edge.example.org', status: 'active' },
];

const tEn: TranslateFn = (key, params) => translate('en', key, params);
const tRu: TranslateFn = (key, params) => translate('ru', key, params);

describe('providerMetaDisplay', () => {
  it('humanizes snake_case and kebab-case keys while preserving technical acronyms', () => {
    expect(humanizeMetaKey('zone_id')).toBe('Zone ID');
    expect(humanizeMetaKey('primary_ip_id_ipv4')).toBe('Primary IP ID IPv4');
    expect(humanizeMetaKey('dns_ttl_seconds')).toBe('DNS TTL Seconds');
    expect(humanizeMetaKey('edge-vm-url')).toBe('Edge VM URL');
    expect(humanizeMetaKey('   ')).toBe('   ');
  });

  it('resolves descriptor node_fields, localizes known builtin EN labels in Russian, and falls back to humanized labels', () => {
    expect(resolveMetaFieldLabel('zone_id', CLOUDFLARE_DESCRIPTOR, tEn, 'en')).toBe('Zone ID');
    expect(resolveMetaFieldLabel('zone_id', CLOUDFLARE_DESCRIPTOR, tRu, 'ru')).toBe('ID зоны');
    expect(resolveMetaFieldLabel('ttl', CLOUDFLARE_DESCRIPTOR, tRu, 'ru')).toBe('TTL (сек)');

    // Custom plugin field label takes precedence over fallback even in Russian
    expect(resolveMetaFieldLabel('dns_pool_id', CUSTOM_PLUGIN_DESCRIPTOR, tRu, 'ru')).toBe(
      'DNS Pool Identifier',
    );
    expect(resolveMetaFieldLabel('account_region', CUSTOM_PLUGIN_DESCRIPTOR, tEn, 'en')).toBe(
      'Account Region',
    );

    // Known key without descriptor uses i18n directly
    expect(resolveMetaFieldLabel('record_name', undefined, tEn, 'en')).toBe('Record Name');
    expect(resolveMetaFieldLabel('record_name', undefined, tRu, 'ru')).toBe('DNS-запись');

    // Unknown key falls back cleanly without exposing raw snake_case
    expect(resolveMetaFieldLabel('failover_pool_id', undefined, tEn, 'en')).toBe('Failover Pool ID');
  });

  it('enriches zone_id with zone name from dnsZones and deduplicates zone_name metadata', () => {
    const withZones = resolveProviderMetaDisplayItems({
      pairs: [
        { key: 'zone_id', value: 'zone-example-001' },
        { key: 'ttl', value: '60' },
        { key: 'proxied', value: 'false' },
      ],
      descriptor: CLOUDFLARE_DESCRIPTOR,
      dnsZones: SAMPLE_ZONES,
      t: tEn,
      lang: 'en',
    });

    expect(withZones).toEqual([
      {
        key: 'zone_id',
        label: 'Zone ID',
        primaryValue: 'example.com',
        secondaryValue: 'zone-example-001',
      },
      { key: 'ttl', label: 'TTL (seconds)', primaryValue: '60' },
      { key: 'proxied', label: 'Proxied', primaryValue: 'false' },
    ]);

    const withMetaZoneName = resolveProviderMetaDisplayItems({
      pairs: [
        { key: 'zone_id', value: 'zone-example-999' },
        { key: 'zone_name', value: 'backup.example.com' },
      ],
      descriptor: CLOUDFLARE_DESCRIPTOR,
      dnsZones: [],
      t: tEn,
      lang: 'en',
    });

    expect(withMetaZoneName).toEqual([
      {
        key: 'zone_id',
        label: 'Zone ID',
        primaryValue: 'backup.example.com',
        secondaryValue: 'zone-example-999',
      },
    ]);

    const idOnly = resolveProviderMetaDisplayItems({
      pairs: [{ key: 'zone_id', value: 'zone-example-999' }],
      descriptor: CLOUDFLARE_DESCRIPTOR,
      dnsZones: [],
      t: tEn,
      lang: 'en',
    });

    expect(idOnly).toEqual([
      {
        key: 'zone_id',
        label: 'Zone ID',
        primaryValue: 'zone-example-999',
      },
    ]);
  });
});

import type { ProviderDescriptorDTO, ProviderZoneDTO } from '@/api/types';
import type { I18nKey, Lang, TranslateFn } from '@/i18n';

const ACRONYM_MAP: Readonly<Record<string, string>> = {
  id: 'ID',
  ip: 'IP',
  ipv4: 'IPv4',
  ipv6: 'IPv6',
  dns: 'DNS',
  ttl: 'TTL',
  vm: 'VM',
  url: 'URL',
  sni: 'SNI',
  api: 'API',
  dc: 'DC',
};

const META_I18N_KEY_BY_KEY = {
  zone_id: 'nodes.ipTab.metaLabels.zone_id',
  zone_name: 'nodes.ipTab.metaLabels.zone_name',
  record_name: 'nodes.ipTab.metaLabels.record_name',
  proxied: 'nodes.ipTab.metaLabels.proxied',
  ttl: 'nodes.ipTab.metaLabels.ttl',
  server_id: 'nodes.ipTab.metaLabels.server_id',
  ip_type: 'nodes.ipTab.metaLabels.ip_type',
  datacenter: 'nodes.ipTab.metaLabels.datacenter',
  home_location: 'nodes.ipTab.metaLabels.home_location',
  location: 'nodes.ipTab.metaLabels.location',
  primary_ip_id_ipv4: 'nodes.ipTab.metaLabels.primary_ip_id_ipv4',
  primary_ip_id_ipv6: 'nodes.ipTab.metaLabels.primary_ip_id_ipv6',
} as const satisfies Record<string, I18nKey>;

type KnownMetaKey = keyof typeof META_I18N_KEY_BY_KEY;

const DEFAULT_EN_META_LABELS: Readonly<Record<KnownMetaKey, string>> = {
  zone_id: 'Zone ID',
  zone_name: 'Zone Name',
  record_name: 'Record Name',
  proxied: 'Proxied',
  ttl: 'TTL (seconds)',
  server_id: 'Server ID',
  ip_type: 'IP Type',
  datacenter: 'Datacenter',
  home_location: 'Home Location',
  location: 'Location',
  primary_ip_id_ipv4: 'Primary IPv4 ID',
  primary_ip_id_ipv6: 'Primary IPv6 ID',
};

export interface ProviderMetaPair {
  key: string;
  value: string;
}

export interface ProviderMetaDisplayItem {
  key: string;
  label: string;
  primaryValue: string;
  secondaryValue?: string;
}

/**
 * Converts a raw snake_case or kebab-case metadata key into a clean title-cased label
 * while preserving networking acronyms such as ID, IP, IPv4, IPv6, DNS, and TTL.
 */
export function humanizeMetaKey(key: string): string {
  const tokens = key
    .trim()
    .split(/[_\-\s]+/)
    .filter(Boolean);
  if (tokens.length === 0) return key;
  return tokens
    .map((token) => {
      const lower = token.toLowerCase();
      const acronym = ACRONYM_MAP[lower];
      if (acronym) return acronym;
      return lower.charAt(0).toUpperCase() + lower.slice(1);
    })
    .join(' ');
}

/**
 * Resolves a human-readable metadata field label from provider descriptor field definitions,
 * localized i18n labels, or a humanized fallback for unknown keys.
 */
export function resolveMetaFieldLabel(
  key: string,
  descriptor: ProviderDescriptorDTO | undefined,
  t: TranslateFn,
  lang: Lang = 'en',
): string {
  const descriptorLabel =
    descriptor?.node_fields?.find((f) => f.key === key)?.label?.trim() ||
    descriptor?.fields?.find((f) => f.key === key)?.label?.trim() ||
    '';
  const knownKey = key in META_I18N_KEY_BY_KEY ? (key as KnownMetaKey) : undefined;

  if (descriptorLabel) {
    if (
      lang !== 'en' &&
      knownKey &&
      descriptorLabel.toLowerCase() === DEFAULT_EN_META_LABELS[knownKey].toLowerCase()
    ) {
      return t(META_I18N_KEY_BY_KEY[knownKey]);
    }
    return descriptorLabel;
  }

  if (knownKey) {
    return t(META_I18N_KEY_BY_KEY[knownKey]);
  }

  return humanizeMetaKey(key);
}

/**
 * Builds structured metadata display items for bound provider strips, enriching `zone_id`
 * with the matching zone name from loaded `dnsZones` or explicit metadata when available.
 */
export function resolveProviderMetaDisplayItems(params: {
  pairs: readonly ProviderMetaPair[];
  descriptor?: ProviderDescriptorDTO;
  dnsZones?: readonly ProviderZoneDTO[];
  t: TranslateFn;
  lang?: Lang;
}): ProviderMetaDisplayItem[] {
  const { pairs, descriptor, dnsZones = [], t, lang = 'en' } = params;
  if (pairs.length === 0) return [];

  const metaMap = new Map(pairs.map((pair) => [pair.key, pair.value]));
  const rawZoneId = (metaMap.get('zone_id') ?? '').trim();
  const metadataZoneName =
    (metaMap.get('zone_name') ?? '').trim() || (metaMap.get('dns_zone_name') ?? '').trim();
  const matchedZoneName = rawZoneId
    ? (dnsZones.find((zone) => zone.id === rawZoneId)?.name?.trim() ?? '')
    : '';
  const resolvedZoneName = matchedZoneName || metadataZoneName;
  const skipMergedZoneName = Boolean(rawZoneId && resolvedZoneName);

  const items: ProviderMetaDisplayItem[] = [];
  for (const pair of pairs) {
    if (skipMergedZoneName && (pair.key === 'zone_name' || pair.key === 'dns_zone_name')) {
      continue;
    }

    const label = resolveMetaFieldLabel(pair.key, descriptor, t, lang);
    if (pair.key === 'zone_id' && resolvedZoneName && resolvedZoneName !== pair.value) {
      items.push({
        key: pair.key,
        label,
        primaryValue: resolvedZoneName,
        secondaryValue: pair.value,
      });
      continue;
    }

    items.push({
      key: pair.key,
      label,
      primaryValue: pair.value,
    });
  }

  return items;
}

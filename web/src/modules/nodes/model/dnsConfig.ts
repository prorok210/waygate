import type { Schemas } from '@/api/types';

export const DNS_TTL_PRESETS = ['', '1', '60', '120', '300', '600', '1800', '3600', '86400'] as const;

export const DNS_MANAGED_META_KEYS = new Set(['zone_id', 'record_name', 'proxied', 'ttl']);

export function normalizeDnsName(raw?: string | null): string {
  return (raw ?? '').trim().replace(/\.+$/, '').toLowerCase();
}

export function providerSupportsZoneListing(
  provider?: Pick<Schemas['ProviderDTO'], 'kind'> | null,
  descriptor?: Schemas['ProviderDescriptorDTO'] | null,
): boolean {
  if (!provider) return false;
  if (descriptor) {
    return Boolean(descriptor.capabilities.can_manage_dns);
  }
  return provider.kind.trim().toLowerCase() === 'cloudflare';
}

export function providerSupportsDnsProxy(
  provider?: Schemas['ProviderDTO'] | null,
  descriptor?: Schemas['ProviderDescriptorDTO'] | null,
): boolean {
  if (descriptor?.node_fields?.some((f) => f.key === 'proxied')) {
    return true;
  }
  if (descriptor) {
    return descriptor.kind.trim().toLowerCase() === 'cloudflare';
  }
  return (provider?.kind ?? '').trim().toLowerCase() === 'cloudflare';
}

export function splitRecordNameForZone(
  recordName: string,
  zoneName: string,
): { subdomain: string; matchesZone: boolean } {
  const normRecord = normalizeDnsName(recordName);
  const normZone = normalizeDnsName(zoneName);
  if (!normZone) {
    return { subdomain: normRecord, matchesZone: false };
  }
  if (!normRecord) {
    return { subdomain: '', matchesZone: true };
  }
  if (normRecord === normZone) {
    return { subdomain: '', matchesZone: true };
  }
  const suffix = `.${normZone}`;
  if (normRecord.endsWith(suffix)) {
    return {
      subdomain: normRecord.slice(0, -suffix.length),
      matchesZone: true,
    };
  }
  return { subdomain: '', matchesZone: false };
}

export function composeFqdnForZone(rawSubdomain: string, zoneName: string): string {
  const normZone = normalizeDnsName(zoneName);
  if (!normZone) return normalizeDnsName(rawSubdomain);

  let sub = normalizeDnsName(rawSubdomain);
  if (sub === '' || sub === '@') {
    return normZone;
  }
  const suffix = `.${normZone}`;
  if (sub === normZone) {
    return normZone;
  }
  if (sub.endsWith(suffix)) {
    sub = sub.slice(0, -suffix.length).replace(/\.+$/, '');
  }
  if (!sub || sub === '@') {
    return normZone;
  }
  return `${sub}.${normZone}`;
}

export function findMatchingZoneForDomain(
  domain: string,
  zones: readonly Schemas['ProviderZoneDTO'][],
): Schemas['ProviderZoneDTO'] | null {
  const normDomain = normalizeDnsName(domain);
  if (!normDomain) return null;

  let best: Schemas['ProviderZoneDTO'] | null = null;
  let bestLen = -1;
  for (const zone of zones) {
    const normZone = normalizeDnsName(zone.name);
    if (!normZone) continue;
    if (normDomain === normZone || normDomain.endsWith(`.${normZone}`)) {
      if (normZone.length > bestLen) {
        best = zone;
        bestLen = normZone.length;
      }
    }
  }
  return best;
}

export function resolveEffectiveDnsZoneId(options: {
  metaZoneId?: string;
  providerDefaultZoneId?: string;
  publicDomain?: string;
  zones: readonly Schemas['ProviderZoneDTO'][];
}): string {
  const explicit = (options.metaZoneId ?? '').trim();
  if (explicit) return explicit;

  const domainMatch = findMatchingZoneForDomain(options.publicDomain ?? '', options.zones);
  if (domainMatch) return domainMatch.id;

  const defaultZone = (options.providerDefaultZoneId ?? '').trim();
  if (defaultZone && (options.zones.length === 0 || options.zones.some((z) => z.id === defaultZone))) {
    return defaultZone;
  }

  if (options.zones.length === 1) {
    return options.zones[0]!.id;
  }

  return '';
}

export function parseProxiedFlag(raw?: string): boolean {
  return (raw ?? '').trim().toLowerCase() === 'true';
}

export function setOrDeleteMetaKey(
  entries: Record<string, string>,
  key: string,
  value: string,
): Record<string, string> {
  const next = { ...entries };
  if (value) {
    next[key] = value;
  } else {
    delete next[key];
  }
  return next;
}

export function applyDnsZoneSelection(params: {
  entries: Record<string, string>;
  nextZoneId: string;
  zones: readonly Schemas['ProviderZoneDTO'][];
  currentSubdomain: string;
  effectiveRecordName?: string;
}): { entries: Record<string, string>; fqdn?: string } {
  const { entries, nextZoneId, zones, currentSubdomain, effectiveRecordName } = params;
  const nextZone = zones.find((z) => z.id === nextZoneId) ?? null;
  const nextEntries = setOrDeleteMetaKey(entries, 'zone_id', nextZoneId);

  let fqdn: string | undefined;
  if (nextZone) {
    if (currentSubdomain) {
      fqdn = composeFqdnForZone(currentSubdomain, nextZone.name);
      nextEntries.record_name = fqdn;
    } else if ((effectiveRecordName ?? entries.record_name ?? '').trim()) {
      fqdn = nextZone.name;
      nextEntries.record_name = fqdn;
    }
  }
  return { entries: nextEntries, fqdn };
}

export function applyDnsSubdomainInput(params: {
  entries: Record<string, string>;
  rawSubdomain: string;
  effectiveZoneId: string;
  selectedZone: Schemas['ProviderZoneDTO'] | null;
}): { entries: Record<string, string>; fqdn: string } {
  const { entries, rawSubdomain, effectiveZoneId, selectedZone } = params;
  const nextEntries: Record<string, string> = effectiveZoneId
    ? { ...entries, zone_id: effectiveZoneId }
    : { ...entries };
  const trimmed = rawSubdomain.trim();
  if (!trimmed) {
    delete nextEntries.record_name;
    return { entries: nextEntries, fqdn: '' };
  }
  const fqdn = selectedZone ? composeFqdnForZone(trimmed, selectedZone.name) : trimmed;
  nextEntries.record_name = fqdn;
  return { entries: nextEntries, fqdn };
}

export interface DnsSelectOption {
  value: string;
  label: string;
  description?: string;
}

export function buildDnsZoneSelectOptions(params: {
  zones: readonly Schemas['ProviderZoneDTO'][];
  defaultZoneId: string;
  effectiveZoneId: string;
  defaultTag: string;
}): DnsSelectOption[] {
  const { zones, defaultZoneId, effectiveZoneId, defaultTag } = params;
  const opts: DnsSelectOption[] = zones.map((zone) => {
    const isDefault = defaultZoneId !== '' && zone.id === defaultZoneId;
    const metaParts = [
      isDefault ? defaultTag : '',
      zone.status && zone.status !== 'active' ? zone.status : '',
    ].filter(Boolean);
    return {
      value: zone.id,
      label: zone.name,
      description: metaParts.length > 0 ? metaParts.join(' · ') : undefined,
    };
  });
  if (effectiveZoneId && !zones.some((z) => z.id === effectiveZoneId)) {
    opts.unshift({ value: effectiveZoneId, label: effectiveZoneId });
  }
  return opts;
}

export function buildDnsTtlSelectOptions(params: {
  ttlValue: string;
  labels: {
    defaultLabel: string;
    autoLabel: string;
    hours: (hours: number) => string;
    minutes: (minutes: number) => string;
    seconds: (seconds: number | string) => string;
  };
}): DnsSelectOption[] {
  const { ttlValue, labels } = params;
  const formatPreset = (val: string): string => {
    if (val === '') return labels.defaultLabel;
    if (val === '1') return labels.autoLabel;
    const sec = Number(val);
    if (sec >= 3600) return labels.hours(sec / 3600);
    if (sec >= 60 && sec % 60 === 0 && sec > 120) {
      return labels.minutes(sec / 60);
    }
    return labels.seconds(sec);
  };
  const presets: DnsSelectOption[] = DNS_TTL_PRESETS.map((val) => ({
    value: val,
    label: formatPreset(val),
  }));
  if (ttlValue && !(DNS_TTL_PRESETS as readonly string[]).includes(ttlValue)) {
    presets.push({ value: ttlValue, label: labels.seconds(ttlValue) });
  }
  return presets;
}

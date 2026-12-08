import type {
  BoundMirrorZoneDTO,
  BoundMirrorZoneInput,
  MirrorDefaultTLSMode,
  MirrorSettingsDTO,
  MirrorSubdomainStrategy,
  MirrorTLSMode,
  UpdateMirrorSettingsRequest,
} from '@/api/types';

export type {
  BoundMirrorZoneDTO,
  BoundMirrorZoneInput,
  MirrorDefaultTLSMode,
  MirrorSettingsDTO,
  MirrorSubdomainStrategy,
  UpdateMirrorSettingsRequest,
};

export const DEFAULT_MIRROR_SETTINGS: MirrorSettingsDTO = {
  zones: [],
  subdomain_strategy: 'word_pair',
  subdomain_prefix: '',
  default_tls_mode: 'auto',
  default_acme_provider: 'letsencrypt',
  default_acme_email: '',
  default_auto_dns: true,
  default_dns_proxied: false,
};

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const PREFIX_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$/;
const ZONE_LABEL_RE = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

export function normalizeZoneName(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/^\.+|\.+$/g, '');
}

export function isValidZoneName(raw: string): boolean {
  const clean = normalizeZoneName(raw);
  if (!clean || clean.length > 240 || !clean.includes('.')) return false;
  const labels = clean.split('.');
  const last = labels[labels.length - 1] ?? '';
  if (!/[a-z]/.test(last)) return false;
  return labels.every((lbl) => ZONE_LABEL_RE.test(lbl));
}

export function zoneSelectionKey(
  zone: Pick<BoundMirrorZoneDTO, 'dns_provider_id' | 'zone_id' | 'zone_name'>,
): string {
  const idPart = zone.zone_id.trim() || normalizeZoneName(zone.zone_name);
  return `${zone.dns_provider_id}:${idPart}`;
}

export function getDefaultBoundZone(zones: readonly BoundMirrorZoneDTO[]): BoundMirrorZoneDTO | undefined {
  const activeZones = zones.filter((z) => !z.provider_missing);
  return activeZones.find((z) => z.is_default) ?? activeZones[0];
}

export function resolveEffectiveDefaultTlsMode(
  preferred: MirrorDefaultTLSMode,
  options: {
    hasBoundZone: boolean;
    zoneCanManageTxt?: boolean;
    listenPort: number;
    dnsProxied: boolean;
  },
): MirrorTLSMode {
  if (preferred === 'custom_pem') return 'custom_pem';
  if (preferred === 'acme_dns01') {
    return options.hasBoundZone && options.zoneCanManageTxt !== false ? 'acme_dns01' : 'acme_alpn01';
  }
  if (preferred === 'acme_alpn01') {
    return options.listenPort === 443 ? 'acme_alpn01' : 'custom_pem';
  }
  // 'auto': prefer ACME DNS-01 when the bound zone supports TXT, otherwise TLS-ALPN-01 on :443, else custom_pem
  if (options.hasBoundZone && options.zoneCanManageTxt !== false) {
    return 'acme_dns01';
  }
  if (options.listenPort === 443 && !options.dnsProxied) {
    return 'acme_alpn01';
  }
  return 'custom_pem';
}

export function matchDomainToBoundZone(
  domain: string,
  zones: readonly BoundMirrorZoneDTO[],
  preferredZoneId?: string,
  preferredZoneName?: string,
): { zone: BoundMirrorZoneDTO; subdomain: string } | null {
  const cleanDomain = domain.trim().toLowerCase().replace(/\.$/, '');
  if (!cleanDomain) return null;

  const activeZones = zones.filter((z) => !z.provider_missing);
  const candidates = [...activeZones].sort((a, b) => {
    const aPreferred =
      (preferredZoneId && a.zone_id === preferredZoneId) ||
      (preferredZoneName && normalizeZoneName(a.zone_name) === normalizeZoneName(preferredZoneName));
    const bPreferred =
      (preferredZoneId && b.zone_id === preferredZoneId) ||
      (preferredZoneName && normalizeZoneName(b.zone_name) === normalizeZoneName(preferredZoneName));
    if (aPreferred !== bPreferred) return aPreferred ? -1 : 1;
    return b.zone_name.length - a.zone_name.length;
  });

  for (const zone of candidates) {
    const zName = normalizeZoneName(zone.zone_name);
    if (!zName) continue;
    const suffix = `.${zName}`;
    if (cleanDomain.endsWith(suffix) && cleanDomain.length > suffix.length) {
      return {
        zone,
        subdomain: cleanDomain.slice(0, cleanDomain.length - suffix.length),
      };
    }
  }
  return null;
}

export interface MirrorSettingsValidationErrors {
  subdomain_prefix?: 'invalidPrefix' | 'prefixRequired';
  default_acme_email?: 'invalidEmail';
}

export function validateMirrorSettingsDraft(draft: MirrorSettingsDTO): {
  errors: MirrorSettingsValidationErrors;
  payload: UpdateMirrorSettingsRequest | null;
} {
  const errors: MirrorSettingsValidationErrors = {};
  const prefix = draft.subdomain_prefix.trim().toLowerCase();
  if (draft.subdomain_strategy === 'prefix_word') {
    if (!prefix) {
      errors.subdomain_prefix = 'prefixRequired';
    } else if (!PREFIX_LABEL_RE.test(prefix)) {
      errors.subdomain_prefix = 'invalidPrefix';
    }
  } else if (prefix && !PREFIX_LABEL_RE.test(prefix)) {
    errors.subdomain_prefix = 'invalidPrefix';
  }

  const email = draft.default_acme_email.trim();
  if (email && !EMAIL_RE.test(email)) {
    errors.default_acme_email = 'invalidEmail';
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  const normalizedZones: BoundMirrorZoneInput[] = draft.zones
    .filter((z) => !z.provider_missing && z.dns_provider_id > 0 && isValidZoneName(z.zone_name))
    .map((z) => ({
      dns_provider_id: z.dns_provider_id,
      zone_id: z.zone_id.trim(),
      zone_name: normalizeZoneName(z.zone_name),
      is_default: Boolean(z.is_default),
    }));

  if (normalizedZones.length > 0 && !normalizedZones.some((z) => z.is_default)) {
    normalizedZones[0]!.is_default = true;
  }

  const proxied =
    draft.default_auto_dns && draft.default_tls_mode !== 'acme_alpn01' ? draft.default_dns_proxied : false;

  return {
    errors,
    payload: {
      zones: normalizedZones,
      subdomain_strategy: draft.subdomain_strategy,
      subdomain_prefix: prefix,
      default_tls_mode: draft.default_tls_mode,
      default_acme_provider: draft.default_acme_provider,
      default_acme_email: email,
      default_auto_dns: draft.default_auto_dns,
      default_dns_proxied: proxied,
    },
  };
}

export function areMirrorSettingsEqual(a: MirrorSettingsDTO, b: MirrorSettingsDTO): boolean {
  if (
    a.subdomain_strategy !== b.subdomain_strategy ||
    a.subdomain_prefix !== b.subdomain_prefix ||
    a.default_tls_mode !== b.default_tls_mode ||
    a.default_acme_provider !== b.default_acme_provider ||
    a.default_acme_email !== b.default_acme_email ||
    a.default_auto_dns !== b.default_auto_dns ||
    a.default_dns_proxied !== b.default_dns_proxied ||
    a.zones.length !== b.zones.length
  ) {
    return false;
  }
  return a.zones.every((za, idx) => {
    const zb = b.zones[idx];
    return (
      zb !== undefined &&
      za.dns_provider_id === zb.dns_provider_id &&
      za.zone_id === zb.zone_id &&
      za.zone_name === zb.zone_name &&
      za.is_default === zb.is_default
    );
  });
}

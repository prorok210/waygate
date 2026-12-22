import type { Schemas } from '@/api/types';
import { MOCK_PROVIDER_CATALOG } from './fixtures';
import { listMockProviders } from './providerStore';

const INITIAL_MOCK_MIRROR_SETTINGS: Schemas['MirrorSettingsDTO'] = {
  zones: [
    {
      dns_provider_id: 2,
      zone_id: 'zone-example-001',
      zone_name: 'example.com',
      is_default: true,
      provider_name: 'cf-dns',
      provider_kind: 'cloudflare',
      can_manage_txt: true,
    },
  ],
  subdomain_strategy: 'word_pair',
  subdomain_prefix: '',
  default_tls_mode: 'auto',
  default_acme_provider: 'letsencrypt',
  default_acme_email: 'ops@example.com',
  default_auto_dns: true,
  default_dns_proxied: false,
};

function cloneMirrorSettings(src: Schemas['MirrorSettingsDTO']): Schemas['MirrorSettingsDTO'] {
  return {
    ...src,
    zones: src.zones.map((z) => ({ ...z })),
  };
}

let mirrorSettingsState: Schemas['MirrorSettingsDTO'] = cloneMirrorSettings(INITIAL_MOCK_MIRROR_SETTINGS);

function hydrateMirrorSettings(raw: Schemas['MirrorSettingsDTO']): Schemas['MirrorSettingsDTO'] {
  const providers = listMockProviders('dns');
  const provById = new Map(providers.map((p) => [p.id, p]));
  const txtByKind = new Map(
    MOCK_PROVIDER_CATALOG.map((d) => [d.kind, Boolean(d.capabilities.can_manage_txt)]),
  );
  return {
    ...raw,
    zones: raw.zones.map((z) => {
      const prov = provById.get(z.dns_provider_id);
      if (!prov) {
        return {
          ...z,
          provider_missing: true,
          can_manage_txt: false,
        };
      }
      return {
        ...z,
        provider_name: prov.name,
        provider_kind: prov.kind,
        can_manage_txt: txtByKind.get(prov.kind) ?? prov.kind === 'cloudflare',
        provider_missing: false,
      };
    }),
  };
}

export function resetMockMirrorSettingsStore(): void {
  mirrorSettingsState = cloneMirrorSettings(INITIAL_MOCK_MIRROR_SETTINGS);
}

export function getMockMirrorSettings(): Schemas['MirrorSettingsDTO'] {
  return hydrateMirrorSettings(cloneMirrorSettings(mirrorSettingsState));
}

export function updateMockMirrorSettings(
  req: Schemas['UpdateMirrorSettingsRequest'],
): Schemas['MirrorSettingsDTO'] {
  const zones = (req.zones ?? []).map((z) => ({
    dns_provider_id: z.dns_provider_id,
    zone_id: z.zone_id.trim(),
    zone_name: z.zone_name
      .trim()
      .toLowerCase()
      .replace(/^\.+|\.+$/g, ''),
    is_default: Boolean(z.is_default),
  }));
  if (zones.length > 0 && !zones.some((z) => z.is_default)) {
    zones[0]!.is_default = true;
  }
  mirrorSettingsState = {
    zones,
    subdomain_strategy: req.subdomain_strategy ?? 'word_pair',
    subdomain_prefix: (req.subdomain_prefix ?? '').trim().toLowerCase(),
    default_tls_mode: req.default_tls_mode ?? 'auto',
    default_acme_provider: req.default_acme_provider ?? 'letsencrypt',
    default_acme_email: (req.default_acme_email ?? '').trim().toLowerCase(),
    default_auto_dns: Boolean(req.default_auto_dns),
    default_dns_proxied: Boolean(req.default_auto_dns && req.default_dns_proxied),
  };
  return getMockMirrorSettings();
}

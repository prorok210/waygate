import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { XRAY_API_PORT, parseStrictPortString } from './clientInboundsModel';
import { stableJson } from './configSyntax';
import { validateAnytlsTransitFields } from './transitInboundAnytls';
import {
  type AnyTransitInboundConfig,
  MAX_TRANSIT_INBOUNDS,
  SINGBOX_CLASH_API_PORT,
  type TransitInboundCoreKind,
  type TransitInboundDraft,
  type TransitInboundFieldErrors,
  draftFromTransitInboundConfig,
  isReservedTransitInboundTag,
  isValidTransitInboundTag,
  parseTransitInbounds,
  resolveTransitInboundEffectiveTlsCertSource,
  resolveTransitOccupiedPorts,
} from './transitInboundsModel';
import {
  normalizeTlsAcmeChallenge,
  normalizeTlsCertSource,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';

function asStr(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

export function validateTransitInboundDraft(params: {
  draft: TransitInboundDraft;
  coreConfig: Record<string, unknown>;
  coreKind: TransitInboundCoreKind;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  editingIndex?: number;
  t: TranslateFn;
}): TransitInboundFieldErrors {
  const { draft, coreConfig, coreKind, node, dnsZones, editingIndex, t } = params;
  const errors: TransitInboundFieldErrors = {};
  const existing = parseTransitInbounds(coreConfig, coreKind);
  const tag = draft.tag.trim().toLowerCase();

  if (!tag) {
    errors.tag = t('transitInbounds.errTagRequired');
  } else if (!isValidTransitInboundTag(tag)) {
    errors.tag = t('transitInbounds.errTagFormat');
  } else if (isReservedTransitInboundTag(tag)) {
    errors.tag = t('transitInbounds.errTagReserved', { tag });
  } else if (existing.some((item, idx) => idx !== editingIndex && item.tag.toLowerCase() === tag)) {
    errors.tag = t('transitInbounds.errTagDuplicate', { tag });
  }

  const occ = resolveTransitOccupiedPorts(coreConfig, coreKind, node, editingIndex);
  const port = parseStrictPortString(draft.port);
  if (port === null) {
    errors.port = t('transitInbounds.errPortRange');
  } else if (port === XRAY_API_PORT) {
    errors.port = t('transitInbounds.errPortApi');
  } else if (coreKind === 'singbox' && port === SINGBOX_CLASH_API_PORT) {
    errors.port = t('transitInbounds.errPortClashApi');
  } else if (port === occ.primaryTransitPort) {
    errors.port = t('transitInbounds.errPortPrimaryTransit', { port });
  } else if (occ.clientPorts.has(port)) {
    errors.port = t('transitInbounds.errPortClient', { port });
  } else if (occ.otherTransitPorts.has(port)) {
    errors.port = t('transitInbounds.errPortDuplicate', { port });
  } else if (occ.coverPorts.has(port)) {
    errors.port = t('transitInbounds.errPortCover', { port });
  }

  const isAnytls = coreKind === 'singbox' && draft.protocol === 'anytls';
  const effSecMode = isAnytls ? 'tls' : draft.security_mode;
  if (effSecMode === 'reality' && draft.cover_tls_port.trim() !== '') {
    const cover = parseStrictPortString(draft.cover_tls_port);
    if (cover === null) {
      errors.cover_tls_port = t('transitInbounds.errCoverRange');
    } else if (
      cover === XRAY_API_PORT ||
      (coreKind === 'singbox' && cover === SINGBOX_CLASH_API_PORT) ||
      cover === occ.primaryTransitPort ||
      cover === port ||
      occ.clientPorts.has(cover) ||
      occ.otherTransitPorts.has(cover)
    ) {
      errors.cover_tls_port = t('transitInbounds.errCoverCollision', { port: cover });
    }
  }

  if (!isAnytls && effSecMode === 'none' && draft.transport === 'vision') {
    errors.transport = t('cores.xrayForm.validationTransitNoneVisionIncompatible');
  }
  if (isAnytls) {
    Object.assign(errors, validateAnytlsTransitFields(draft, t));
  }

  if (effSecMode === 'tls') {
    const parentSource =
      coreKind === 'xray' ? normalizeTlsCertSource(coreConfig.transit_tls_cert_source) : 'custom';
    const effSource = resolveTransitInboundEffectiveTlsCertSource(draft, coreKind, coreConfig);
    if (effSource === 'managed_acme') {
      const parentChallenge =
        coreKind === 'xray' ? normalizeTlsAcmeChallenge(coreConfig.transit_tls_acme_challenge) : '';
      const issue = validateManagedAcmeTlsFields({
        tlsSni: draft.tls_sni,
        challenge: draft.tls_acme_challenge || parentChallenge,
        cdnPort: draft.cdn_port,
        node,
        dnsZones,
      });
      if (issue === 'dns_provider_required') {
        errors.tls_sni = t('cores.xrayForm.validationTransitTlsAcmeDnsProviderRequired');
      } else if (issue === 'domain_required') {
        errors.tls_sni = t('cores.xrayForm.validationTransitTlsAcmeDomainRequired');
      } else if (issue === 'domain_outside_zones') {
        errors.tls_sni = t('cores.xrayForm.validationTransitTlsAcmeDomainOutsideZones');
      } else if (issue === 'alpn_port_443_required') {
        errors.cdn_port = t('cores.xrayForm.validationTransitTlsAlpnPort443Required');
      }
    } else {
      const effCert =
        draft.tls_cert_file.trim() ||
        (coreKind === 'xray' && parentSource !== 'managed_acme'
          ? asStr(coreConfig.transit_tls_cert_file).trim()
          : '');
      const effKey =
        draft.tls_key_file.trim() ||
        (coreKind === 'xray' && parentSource !== 'managed_acme'
          ? asStr(coreConfig.transit_tls_key_file).trim()
          : '');
      if (!effCert) errors.tls_cert_file = t('cores.xrayForm.validationTransitTlsCertRequired');
      if (!effKey) errors.tls_key_file = t('cores.xrayForm.validationTransitTlsKeyRequired');
    }
  }

  if (effSecMode !== 'reality' && draft.cdn_port.trim() !== '') {
    if (parseStrictPortString(draft.cdn_port) === null) {
      errors.cdn_port = t('cores.xrayForm.inboundsErrCdnPortRange');
    }
  }

  return errors;
}

export function validateAllTransitInbounds(
  coreConfig: Record<string, unknown>,
  coreKind: TransitInboundCoreKind,
  node: Schemas['NodeDTO'] | undefined,
  t: TranslateFn,
  dnsZones?: readonly Schemas['ProviderZoneDTO'][],
): string | null {
  const list = parseTransitInbounds(coreConfig, coreKind);
  if (list.length > MAX_TRANSIT_INBOUNDS) {
    return t('transitInbounds.errMaxCount');
  }
  for (let i = 0; i < list.length; i += 1) {
    const item = list[i]!;
    const draft = draftFromTransitInboundConfig(item, coreKind);
    const errs = validateTransitInboundDraft({
      draft,
      coreConfig,
      coreKind,
      node,
      dnsZones,
      editingIndex: i,
      t,
    });
    const first = Object.values(errs).find(Boolean);
    if (first) {
      return t('transitInbounds.validationPrefix', { tag: item.tag || `#${i + 1}`, message: first });
    }
  }
  return null;
}

export function countBoundChainsByTransitInboundTag(
  nodeId: number | undefined,
  chains: readonly Schemas['ChainDTO'][],
): Map<string, Schemas['ChainDTO'][]> {
  const byTag = new Map<string, Schemas['ChainDTO'][]>();
  if (!nodeId) return byTag;
  for (const chain of chains) {
    for (const hop of chain.hops) {
      if (hop.kind !== 'node' || hop.node_id !== nodeId || hop.hop_order === 0) continue;
      if (hop.transit_family === 'wg0') continue;
      const tags = [(hop.transit_inbound_tag ?? '').trim()];
      const fbTag = (hop.fallback_transit_inbound_tag ?? '').trim();
      if (fbTag !== '') tags.push(fbTag);
      for (const tag of tags) {
        const list = byTag.get(tag) ?? [];
        if (!list.some((c) => c.id === chain.id)) {
          list.push(chain);
          byTag.set(tag, list);
        }
      }
    }
  }
  return byTag;
}

export function isTransitInboundStagedDiff(
  item: AnyTransitInboundConfig,
  savedItems: readonly AnyTransitInboundConfig[],
): boolean {
  const saved = savedItems.find((s) => s.tag === item.tag);
  if (!saved) return true;
  return stableJson(item) !== stableJson(saved);
}

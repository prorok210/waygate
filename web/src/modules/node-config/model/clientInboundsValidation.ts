import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { resolveTerminatingHopIdx } from '@/modules/chains';
import {
  type InboundFieldErrors,
  MAX_XRAY_CLIENT_INBOUNDS,
  XRAY_API_PORT,
  type XrayClientInboundDraft,
  draftFromInboundConfig,
  isReservedInboundTag,
  isValidInboundTagFormat,
  parseStrictPortString,
  parseXrayClientInbounds,
  resolveNodeOccupiedPorts,
} from './clientInboundsModel';
import { stableJson } from './configSyntax';
import { formatXMuxRangeError } from './nodeNumericValidation';
import {
  normalizeTlsAcmeChallenge,
  normalizeTlsCertSource,
  resolveEffectiveInboundTlsCertSource,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';

function asStr(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

export function validateInboundDraft(params: {
  draft: XrayClientInboundDraft;
  coreConfig: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  editingIndex?: number;
  t: TranslateFn;
}): InboundFieldErrors {
  const { draft, coreConfig, node, dnsZones, editingIndex, t } = params;
  const errors: InboundFieldErrors = {};
  const existing = parseXrayClientInbounds(coreConfig);
  const tag = draft.tag.trim().toLowerCase();

  if (!tag) {
    errors.tag = t('cores.xrayForm.inboundsErrTagRequired');
  } else if (!isValidInboundTagFormat(tag)) {
    errors.tag = t('cores.xrayForm.inboundsErrTagFormat');
  } else if (isReservedInboundTag(tag)) {
    errors.tag = t('cores.xrayForm.inboundsErrTagReserved', { tag });
  } else if (existing.some((ib, idx) => idx !== editingIndex && ib.tag.toLowerCase() === tag)) {
    errors.tag = t('cores.xrayForm.inboundsErrTagDuplicate', { tag });
  }

  const { primaryPort, transitPort, primaryCoverPort, primaryUsesMux, otherInboundPorts, otherCoverPorts } =
    resolveNodeOccupiedPorts(coreConfig, node, editingIndex);

  const port = parseStrictPortString(draft.port);
  if (port === null) {
    errors.port = t('cores.xrayForm.inboundsErrPortRange');
  } else if (port === XRAY_API_PORT) {
    errors.port = t('cores.xrayForm.inboundsErrPortApi');
  } else if (port === transitPort) {
    errors.port = t('cores.xrayForm.inboundsErrPortTransit', { port });
  } else if (primaryPort !== null && port === primaryPort) {
    errors.port = t('cores.xrayForm.inboundsErrPortPrimary', { port });
  } else if (primaryUsesMux && port === 443 && !draft.behind_sni_mux && draft.security_mode !== 'none') {
    errors.port = t('cores.xrayForm.inboundsErrPortSniMuxPublic443');
  } else if ((primaryCoverPort !== null && port === primaryCoverPort) || otherCoverPorts.has(port)) {
    errors.port = t('cores.xrayForm.inboundsErrPortCover', { port });
  } else if (otherInboundPorts.has(port)) {
    errors.port = t('cores.xrayForm.inboundsErrPortDuplicate', { port });
  } else if (
    Array.isArray(coreConfig.transit_inbounds) &&
    coreConfig.transit_inbounds.some(
      (item) => typeof item === 'object' && item !== null && (item as { port?: unknown }).port === port,
    )
  ) {
    errors.port = t('cores.xrayForm.inboundsErrPortTransit', { port });
  }

  if (draft.security_mode === 'reality' && draft.cover_tls_port.trim() !== '') {
    const cover = parseStrictPortString(draft.cover_tls_port);
    if (cover === null) {
      errors.cover_tls_port = t('cores.xrayForm.inboundsErrCoverPortRange');
    } else if (
      cover === XRAY_API_PORT ||
      cover === transitPort ||
      (primaryPort !== null && cover === primaryPort) ||
      cover === port ||
      otherInboundPorts.has(cover)
    ) {
      errors.cover_tls_port = t('cores.xrayForm.inboundsErrCoverPortCollision', { port: cover });
    }
  }

  if (draft.security_mode === 'none' && draft.transport === 'vision') {
    errors.transport = t('cores.xrayForm.validationNoneVisionIncompatible');
  }

  if (draft.behind_sni_mux) {
    if (draft.security_mode === 'none') {
      errors.behind_sni_mux = t('cores.xrayForm.inboundsErrSniMuxNone');
    } else if (port === 443) {
      errors.behind_sni_mux = t('cores.xrayForm.inboundsErrSniMuxPort443');
    }
  }

  if (draft.security_mode === 'tls') {
    const parentSource = normalizeTlsCertSource(coreConfig.tls_cert_source);
    const effSource = resolveEffectiveInboundTlsCertSource({
      inboundSource: draft.tls_cert_source,
      inboundCertFile: draft.tls_cert_file,
      inboundKeyFile: draft.tls_key_file,
      parentSource,
    });
    if (effSource === 'managed_acme') {
      const parentChallenge = normalizeTlsAcmeChallenge(coreConfig.tls_acme_challenge);
      const effChallenge = draft.tls_acme_challenge || parentChallenge;
      const issue = validateManagedAcmeTlsFields({
        tlsSni: draft.tls_sni,
        challenge: effChallenge,
        cdnPort: draft.cdn_port,
        node,
        dnsZones,
      });
      if (issue === 'dns_provider_required') {
        errors.tls_sni = t('cores.xrayForm.validationTlsAcmeDnsProviderRequired');
      } else if (issue === 'domain_required') {
        errors.tls_sni = t('cores.xrayForm.validationTlsAcmeDomainRequired');
      } else if (issue === 'domain_outside_zones') {
        errors.tls_sni = t('cores.xrayForm.validationTlsAcmeDomainOutsideZones');
      } else if (issue === 'alpn_port_443_required') {
        errors.cdn_port = t('cores.xrayForm.validationTlsAlpnPort443Required');
      }
    } else {
      const effectiveCert =
        draft.tls_cert_file.trim() ||
        (parentSource !== 'managed_acme' ? asStr(coreConfig.tls_cert_file).trim() : '');
      const effectiveKey =
        draft.tls_key_file.trim() ||
        (parentSource !== 'managed_acme' ? asStr(coreConfig.tls_key_file).trim() : '');
      if (!effectiveCert) errors.tls_cert_file = t('cores.xrayForm.validationTlsCertRequired');
      if (!effectiveKey) errors.tls_key_file = t('cores.xrayForm.validationTlsKeyRequired');
    }
  }

  if (draft.security_mode !== 'reality' && draft.cdn_port.trim() !== '') {
    if (parseStrictPortString(draft.cdn_port) === null) {
      errors.cdn_port = t('cores.xrayForm.inboundsErrCdnPortRange');
    }
  }

  if (draft.transport === 'xhttp' && draft.x_padding_bytes.trim() !== '') {
    const padErr = formatXMuxRangeError(draft.x_padding_bytes.trim(), t);
    if (padErr) errors.x_padding_bytes = padErr;
  }

  if (draft.xhttp_download.enabled) {
    if (draft.transport !== 'xhttp') {
      errors.xhttp_download = t('cores.xrayForm.validationSplitRequiresXhttp');
    } else if (draft.xhttp_download.target_mode === 'explicit' && !draft.xhttp_download.address.trim()) {
      errors.xhttp_download = t('cores.xrayForm.validationSplitAddressRequired');
    } else if (draft.xhttp_download.target_mode === 'node' && !draft.xhttp_download.node_id) {
      errors.xhttp_download = t('cores.xrayForm.validationSplitNodeRequired');
    } else if (
      draft.xhttp_download.port !== undefined &&
      (draft.xhttp_download.port < 1 || draft.xhttp_download.port > 65535)
    ) {
      errors.xhttp_download = t('cores.xrayForm.inboundsErrDownloadPortRange');
    }
  }

  return errors;
}

export function validateAllClientInbounds(
  coreConfig: Record<string, unknown>,
  node: Schemas['NodeDTO'] | undefined,
  t: TranslateFn,
  dnsZones?: readonly Schemas['ProviderZoneDTO'][],
): string | null {
  const inbounds = parseXrayClientInbounds(coreConfig);
  if (inbounds.length > MAX_XRAY_CLIENT_INBOUNDS) {
    return t('cores.xrayForm.inboundsErrMaxCount');
  }
  for (let i = 0; i < inbounds.length; i += 1) {
    const ib = inbounds[i]!;
    const draft = draftFromInboundConfig(ib);
    const errs = validateInboundDraft({ draft, coreConfig, node, dnsZones, editingIndex: i, t });
    const firstMsg = Object.values(errs).find(Boolean);
    if (firstMsg) {
      return t('cores.xrayForm.inboundsWorkbenchValidationPrefix', {
        tag: ib.tag || `#${i + 1}`,
        message: firstMsg,
      });
    }
  }
  return null;
}

export function countBoundChainsByInboundTag(
  nodeId: number | undefined,
  chains: readonly Schemas['ChainDTO'][],
  nodes: readonly Schemas['NodeDTO'][],
): Map<string, Schemas['ChainDTO'][]> {
  const byTag = new Map<string, Schemas['ChainDTO'][]>();
  if (!nodeId) return byTag;
  const nodesById = new Map<number, Schemas['NodeDTO']>(nodes.map((n) => [n.id, n]));

  for (const chain of chains) {
    const sorted = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
    const termIdx = resolveTerminatingHopIdx(
      sorted.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
      nodesById,
    );
    if (termIdx < 0) continue;
    const termHop = sorted[termIdx];
    if (!termHop || termHop.node_id !== nodeId) continue;

    const tag = (chain.client_inbound_tag ?? '').trim();
    const list = byTag.get(tag) ?? [];
    list.push(chain);
    byTag.set(tag, list);
  }
  return byTag;
}

export function isInboundStagedDiff(
  inbound: Schemas['XrayClientInboundConfig'],
  savedInbounds: readonly Schemas['XrayClientInboundConfig'][],
): boolean {
  const saved = savedInbounds.find((item) => item.tag === inbound.tag);
  if (!saved) return true;
  return stableJson(inbound) !== stableJson(saved);
}

import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { stableJson } from './configSyntax';
import { parseShortIdsInput } from './nodeCoreModel';
import { applyAnytlsFallback, readAnytlsFallback, validateAnytlsFallback } from './singboxAnytlsFallback';
import {
  type SingboxMasqueradeFormState,
  buildSingboxMasqueradeFromForm,
  masqueradeFormStateFromValue,
  validateSingboxMasqueradeForm,
} from './singboxMasquerade';
import {
  SINGBOX_ALPN_OPTIONS,
  type SingboxAlpnToken,
  type SingboxProtocol,
  createDefaultSingboxInbound,
  isSingboxInboundUDP,
  isValidSingboxPortHopping,
} from './singboxModel';
import {
  normalizeOptionalTlsCertSource,
  normalizeTlsAcmeChallenge,
  resolveEffectiveInboundTlsCertSource,
  validateManagedAcmeTlsFields,
} from './tlsCertsModel';

export interface SingboxInboundDraft extends SingboxMasqueradeFormState {
  tag: string;
  label: string;
  enabled: boolean;
  protocol: SingboxProtocol;
  port: string;
  listen: string;
  accept_proxy_protocol: boolean;
  security_mode: 'tls' | 'reality' | 'none';
  tls_cert_source: '' | Schemas['XrayTLSCertSource'];
  tls_acme_challenge: '' | Schemas['XrayTLSACMEChallenge'];
  tls_cert_file: string;
  tls_key_file: string;
  tls_sni: string;
  tls_alpn: SingboxAlpnToken[];
  tls_insecure: boolean;
  reality_mode: '' | 'self_steal' | 'external';
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: string;
  short_ids: string[];
  client_fingerprint: string;
  transport: 'vision' | 'ws' | 'grpc';
  ws_path: string;
  ws_host: string;
  grpc_service_name: string;
  cdn_host: string;
  cdn_port: string;
  port_hopping: string;
  obfs: '' | 'salamander';
  obfs_password: string;
  up_mbps: string;
  down_mbps: string;
  ignore_client_bandwidth: boolean;
  congestion_control: 'bbr' | 'cubic' | 'new_reno';
  zero_rtt_handshake: boolean;
  auth_timeout: string;
  heartbeat: string;
  padding_scheme_text: string;
  idle_session_check_interval: string;
  idle_session_timeout: string;
  min_idle_session: string;
  fallback_server: string;
  fallback_server_port: string;
}

export interface SingboxInboundFieldErrors {
  tag?: string;
  port?: string;
  listen?: string;
  transport?: string;
  tls_cert_file?: string;
  tls_key_file?: string;
  tls_sni?: string;
  cover_tls_port?: string;
  cdn_port?: string;
  port_hopping?: string;
  masquerade?: string;
  obfs_password?: string;
  auth_timeout?: string;
  heartbeat?: string;
  idle_session_check_interval?: string;
  idle_session_timeout?: string;
  fallback_server?: string;
  fallback_server_port?: string;
}

const SLUG_RE = /^[a-z0-9](?:[a-z0-9_]|-[a-z0-9_])*$/;
const GO_DURATION_RE = /^(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+$/;

function parseOptionalInt(raw: string): number | undefined {
  const t = raw.trim();
  if (!t || !/^\d+$/.test(t)) return undefined;
  return Number.parseInt(t, 10);
}

function normalizeTlsAlpn(raw: readonly string[] | undefined): SingboxAlpnToken[] {
  if (!raw || raw.length === 0) return [];
  const selected = new Set<SingboxAlpnToken>();
  for (const part of raw) {
    const token = part.trim().toLowerCase();
    if (token === 'h3' || token === 'h2' || token === 'http/1.1') {
      selected.add(token);
    }
  }
  return SINGBOX_ALPN_OPTIONS.filter((opt) => selected.has(opt));
}

export function draftFromSingboxInbound(ib: Schemas['SingboxInboundConfig']): SingboxInboundDraft {
  const protocol = (ib.protocol as SingboxProtocol) || 'hysteria2';
  const sec =
    protocol === 'vless'
      ? ((ib.security_mode === 'tls' || ib.security_mode === 'none' ? ib.security_mode : 'reality') as
          'tls' | 'reality' | 'none')
      : 'tls';
  return {
    tag: ib.tag ?? '',
    label: ib.label ?? '',
    enabled: ib.enabled !== false,
    protocol,
    port: ib.port ? String(ib.port) : '',
    listen: ib.listen ?? '',
    accept_proxy_protocol: ib.accept_proxy_protocol === true,
    security_mode: sec,
    tls_cert_source: normalizeOptionalTlsCertSource(ib.tls_cert_source),
    tls_acme_challenge: normalizeTlsAcmeChallenge(ib.tls_acme_challenge),
    tls_cert_file: ib.tls_cert_file ?? '',
    tls_key_file: ib.tls_key_file ?? '',
    tls_sni: ib.tls_sni ?? '',
    tls_alpn: normalizeTlsAlpn(ib.tls_alpn),
    tls_insecure: ib.tls_insecure === true,
    reality_mode: (ib.reality_mode as '' | 'self_steal' | 'external') ?? '',
    reality_sni: ib.reality_sni ?? '',
    reality_dest: ib.reality_dest ?? '',
    cover_tls_port: ib.cover_tls_port ? String(ib.cover_tls_port) : '',
    short_ids: ib.short_ids ?? [],
    client_fingerprint: ib.client_fingerprint ?? '',
    transport: (ib.transport === 'ws' || ib.transport === 'grpc' ? ib.transport : 'vision') as
      'vision' | 'ws' | 'grpc',
    ws_path: ib.ws_path ?? '',
    ws_host: ib.ws_host ?? '',
    grpc_service_name: ib.grpc_service_name ?? '',
    cdn_host: ib.cdn_host ?? '',
    cdn_port: ib.cdn_port ? String(ib.cdn_port) : '',
    port_hopping: ib.port_hopping ?? '',
    ...masqueradeFormStateFromValue(ib.masquerade),
    obfs: ib.obfs === 'salamander' ? 'salamander' : '',
    obfs_password: ib.obfs_password ?? '',
    up_mbps: ib.up_mbps ? String(ib.up_mbps) : '',
    down_mbps: ib.down_mbps ? String(ib.down_mbps) : '',
    ignore_client_bandwidth: ib.ignore_client_bandwidth === true,
    congestion_control: (ib.congestion_control === 'cubic' || ib.congestion_control === 'new_reno'
      ? ib.congestion_control
      : 'bbr') as 'bbr' | 'cubic' | 'new_reno',
    zero_rtt_handshake: ib.zero_rtt_handshake === true,
    auth_timeout: ib.auth_timeout ?? '',
    heartbeat: ib.heartbeat ?? '',
    padding_scheme_text: (ib.padding_scheme ?? []).join('\n'),
    idle_session_check_interval: ib.idle_session_check_interval ?? '',
    idle_session_timeout: ib.idle_session_timeout ?? '',
    min_idle_session: ib.min_idle_session ? String(ib.min_idle_session) : '',
    ...readAnytlsFallback(ib),
  };
}

export function createSingboxInboundDraft(
  protocol: SingboxProtocol,
  existing: readonly Schemas['SingboxInboundConfig'][],
): SingboxInboundDraft {
  return draftFromSingboxInbound(createDefaultSingboxInbound(protocol, existing));
}

export function switchSingboxDraftProtocol(
  prev: SingboxInboundDraft,
  nextProtocol: SingboxProtocol,
  existing: readonly Schemas['SingboxInboundConfig'][],
  touched: { tag: boolean; port: boolean },
): SingboxInboundDraft {
  const fresh = createSingboxInboundDraft(nextProtocol, existing);
  return {
    ...fresh,
    tag: touched.tag ? prev.tag : fresh.tag,
    port: touched.port ? prev.port : fresh.port,
    label: prev.label,
    enabled: prev.enabled,
    listen: prev.listen,
    tls_cert_source: prev.tls_cert_source,
    tls_acme_challenge: prev.tls_acme_challenge,
    tls_cert_file: prev.tls_cert_source === 'managed_acme' ? '' : prev.tls_cert_file || fresh.tls_cert_file,
    tls_key_file: prev.tls_cert_source === 'managed_acme' ? '' : prev.tls_key_file || fresh.tls_key_file,
    tls_sni: prev.tls_sni,
    cdn_host: prev.cdn_host,
    cdn_port: prev.cdn_port,
  };
}

export function singboxInboundFromDraft(draft: SingboxInboundDraft): Schemas['SingboxInboundConfig'] {
  const out: Schemas['SingboxInboundConfig'] = {
    tag: draft.tag.trim(),
    protocol: draft.protocol,
    port: parseOptionalInt(draft.port) ?? 8443,
    enabled: draft.enabled,
    security_mode: draft.protocol === 'vless' ? draft.security_mode : 'tls',
  };
  if (draft.label.trim()) out.label = draft.label.trim();
  if (draft.listen.trim()) out.listen = draft.listen.trim();
  if (!isSingboxInboundUDP(draft.protocol) && draft.accept_proxy_protocol) {
    out.accept_proxy_protocol = true;
  }
  if (draft.cdn_host.trim()) out.cdn_host = draft.cdn_host.trim();
  const cdnPort = parseOptionalInt(draft.cdn_port);
  if (cdnPort) out.cdn_port = cdnPort;

  if (out.security_mode === 'tls') {
    const certSource = resolveEffectiveInboundTlsCertSource({
      inboundSource: draft.tls_cert_source,
      inboundCertFile: draft.tls_cert_file,
      inboundKeyFile: draft.tls_key_file,
      parentSource: 'custom',
    });
    if (certSource === 'managed_acme') {
      out.tls_cert_source = 'managed_acme';
      out.tls_acme_challenge = draft.tls_acme_challenge === 'tls_alpn01' ? 'tls_alpn01' : 'dns01';
    } else {
      if (draft.tls_cert_source === 'custom') out.tls_cert_source = 'custom';
      if (draft.tls_cert_file.trim()) out.tls_cert_file = draft.tls_cert_file.trim();
      if (draft.tls_key_file.trim()) out.tls_key_file = draft.tls_key_file.trim();
    }
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim();
    if (draft.tls_alpn.length > 0) out.tls_alpn = [...draft.tls_alpn];
    if (draft.tls_insecure) out.tls_insecure = true;
  } else if (out.security_mode === 'reality') {
    if (draft.reality_mode) out.reality_mode = draft.reality_mode;
    if (draft.reality_sni.trim()) out.reality_sni = draft.reality_sni.trim();
    if (draft.reality_dest.trim()) out.reality_dest = draft.reality_dest.trim();
    const coverPort = parseOptionalInt(draft.cover_tls_port);
    if (coverPort) out.cover_tls_port = coverPort;
    const sids = parseShortIdsInput(draft.short_ids.join(','));
    if (sids.length > 0) out.short_ids = sids;
  } else {
    if (draft.tls_sni.trim()) out.tls_sni = draft.tls_sni.trim();
    if (draft.tls_alpn.length > 0) out.tls_alpn = [...draft.tls_alpn];
  }
  if (draft.protocol === 'vless' && draft.client_fingerprint.trim()) {
    out.client_fingerprint = draft.client_fingerprint.trim();
  }

  applyProtocolFieldsToInbound(out, draft);
  return out;
}

function applyProtocolFieldsToInbound(out: Schemas['SingboxInboundConfig'], draft: SingboxInboundDraft) {
  if (draft.protocol === 'hysteria2') {
    if (draft.port_hopping.trim()) out.port_hopping = draft.port_hopping.trim();
    const masq = buildSingboxMasqueradeFromForm(draft);
    if (masq !== undefined) out.masquerade = masq;
    if (draft.obfs === 'salamander') {
      out.obfs = 'salamander';
      out.obfs_password = draft.obfs_password;
    }
    const up = parseOptionalInt(draft.up_mbps);
    const down = parseOptionalInt(draft.down_mbps);
    if (up) out.up_mbps = up;
    if (down) out.down_mbps = down;
    if (draft.ignore_client_bandwidth) out.ignore_client_bandwidth = true;
    return;
  }
  if (draft.protocol === 'tuic') {
    if (draft.congestion_control) out.congestion_control = draft.congestion_control;
    if (draft.zero_rtt_handshake) out.zero_rtt_handshake = true;
    if (draft.auth_timeout.trim()) out.auth_timeout = draft.auth_timeout.trim();
    if (draft.heartbeat.trim()) out.heartbeat = draft.heartbeat.trim();
    return;
  }
  if (draft.protocol === 'anytls') {
    const padding = draft.padding_scheme_text
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean);
    if (padding.length > 0) out.padding_scheme = padding;
    if (draft.idle_session_check_interval.trim()) {
      out.idle_session_check_interval = draft.idle_session_check_interval.trim();
    }
    if (draft.idle_session_timeout.trim()) out.idle_session_timeout = draft.idle_session_timeout.trim();
    const minIdle = parseOptionalInt(draft.min_idle_session);
    if (minIdle) out.min_idle_session = minIdle;
    applyAnytlsFallback(out, draft.fallback_server, draft.fallback_server_port);
    return;
  }
  out.transport = draft.transport;
  if (draft.transport === 'ws') {
    if (draft.ws_path.trim()) out.ws_path = draft.ws_path.trim();
    if (draft.ws_host.trim()) out.ws_host = draft.ws_host.trim();
  }
  if (draft.transport === 'grpc' && draft.grpc_service_name.trim()) {
    out.grpc_service_name = draft.grpc_service_name.trim();
  }
}

export function validateSingboxInboundDraft({
  draft,
  existingInbounds,
  transitPort,
  editingIndex,
  node,
  dnsZones,
  t,
}: {
  draft: SingboxInboundDraft;
  existingInbounds: readonly Schemas['SingboxInboundConfig'][];
  transitPort: number;
  editingIndex?: number;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  t: TranslateFn;
}): SingboxInboundFieldErrors {
  const errs: SingboxInboundFieldErrors = {};
  const tag = draft.tag.trim();
  if (!tag || tag.length > 32 || !SLUG_RE.test(tag)) {
    errs.tag = t('cores.singboxForm.validationInvalidTag', { tag: tag || '(empty)' });
  } else {
    const dupTag = existingInbounds.some((ib, idx) => idx !== editingIndex && ib.tag === tag);
    if (dupTag) errs.tag = t('cores.singboxForm.validationDuplicateTag', { tag });
  }

  const port = parseOptionalInt(draft.port);
  const net = isSingboxInboundUDP(draft.protocol) ? 'udp' : 'tcp';
  if (!port || port < 1 || port > 65535) {
    errs.port = t('cores.singboxForm.validationInvalidPort', { tag: tag || 'inbound' });
  } else {
    const dupPort = existingInbounds.some((ib, idx) => {
      if (idx === editingIndex) return false;
      const ibNet = isSingboxInboundUDP(ib.protocol) ? 'udp' : 'tcp';
      return ibNet === net && ib.port === port;
    });
    if (dupPort) errs.port = t('cores.singboxForm.validationDuplicatePort', { tag: tag || 'inbound', port });
    else if (net === 'tcp' && port === transitPort) {
      errs.port = t('cores.singboxForm.validationTransitPortCollision', { tag: tag || 'inbound', port });
    }
  }

  if (draft.protocol === 'vless' && draft.security_mode === 'none') {
    const listen = draft.listen.trim();
    if (listen && listen !== '127.0.0.1' && listen !== '::1') {
      errs.listen = t('cores.singboxForm.validationNoneRequiresLoopback');
    }
    if (draft.transport === 'vision') {
      errs.transport = t('cores.singboxForm.validationNoneVisionIncompatible');
    }
  }

  if (draft.protocol !== 'vless' || draft.security_mode === 'tls') {
    const effSource = resolveEffectiveInboundTlsCertSource({
      inboundSource: draft.tls_cert_source,
      inboundCertFile: draft.tls_cert_file,
      inboundKeyFile: draft.tls_key_file,
      parentSource: 'custom',
    });
    if (effSource === 'managed_acme') {
      const issue = validateManagedAcmeTlsFields({
        tlsSni: draft.tls_sni,
        challenge: draft.tls_acme_challenge,
        cdnPort: draft.cdn_port,
        node,
        dnsZones,
      });
      if (issue === 'dns_provider_required') {
        errs.tls_sni = t('cores.xrayForm.validationTlsAcmeDnsProviderRequired');
      } else if (issue === 'domain_required') {
        errs.tls_sni = t('cores.xrayForm.validationTlsAcmeDomainRequired');
      } else if (issue === 'domain_outside_zones') {
        errs.tls_sni = t('cores.xrayForm.validationTlsAcmeDomainOutsideZones');
      } else if (issue === 'alpn_port_443_required') {
        errs.cdn_port = t('cores.xrayForm.validationTlsAlpnPort443Required');
      }
    } else {
      if (!draft.tls_cert_file.trim()) {
        errs.tls_cert_file = t('cores.singboxForm.validationTlsCertRequired', { tag: tag || 'inbound' });
      }
      if (!draft.tls_key_file.trim()) {
        errs.tls_key_file = t('cores.singboxForm.validationTlsKeyRequired', { tag: tag || 'inbound' });
      }
    }
  }

  const coverPort = parseOptionalInt(draft.cover_tls_port);
  if (draft.cover_tls_port.trim() && (!coverPort || coverPort < 1 || coverPort > 65535)) {
    errs.cover_tls_port = t('cores.singboxForm.validationInvalidPort', { tag: tag || 'inbound' });
  }
  const cdnPort = parseOptionalInt(draft.cdn_port);
  if (draft.cdn_port.trim() && (!cdnPort || cdnPort < 1 || cdnPort > 65535)) {
    errs.cdn_port = t('cores.singboxForm.validationInvalidPort', { tag: tag || 'inbound' });
  }

  if (draft.protocol === 'hysteria2') {
    if (draft.port_hopping.trim() && !isValidSingboxPortHopping(draft.port_hopping)) {
      errs.port_hopping = t('cores.singboxForm.validationInvalidPortHopping', { tag: tag || 'inbound' });
    }
    if (draft.obfs === 'salamander' && !draft.obfs_password.trim()) {
      errs.obfs_password = t('cores.singboxForm.validationObfsPasswordRequired', { tag: tag || 'inbound' });
    }
    const masqErr = validateSingboxMasqueradeForm(draft, t);
    if (masqErr) errs.masquerade = masqErr;
  }

  if (draft.protocol === 'tuic') {
    if (draft.auth_timeout.trim() && !GO_DURATION_RE.test(draft.auth_timeout.trim())) {
      errs.auth_timeout = t('cores.singboxForm.validationPositiveDuration');
    }
    if (draft.heartbeat.trim() && !GO_DURATION_RE.test(draft.heartbeat.trim())) {
      errs.heartbeat = t('cores.singboxForm.validationPositiveDuration');
    }
  }

  if (draft.protocol === 'anytls') {
    if (
      draft.idle_session_check_interval.trim() &&
      !GO_DURATION_RE.test(draft.idle_session_check_interval.trim())
    ) {
      errs.idle_session_check_interval = t('cores.singboxForm.validationPositiveDuration');
    }
    if (draft.idle_session_timeout.trim() && !GO_DURATION_RE.test(draft.idle_session_timeout.trim())) {
      errs.idle_session_timeout = t('cores.singboxForm.validationPositiveDuration');
    }
    Object.assign(errs, validateAnytlsFallback(draft.fallback_server, draft.fallback_server_port, port, t));
  }

  return errs;
}

export function isSingboxInboundStagedDiff(
  ib: Schemas['SingboxInboundConfig'],
  savedInbounds: readonly Schemas['SingboxInboundConfig'][],
): boolean {
  const prev = savedInbounds.find((item) => item.tag === ib.tag);
  if (!prev) return true;
  return stableJson(ib) !== stableJson(prev);
}

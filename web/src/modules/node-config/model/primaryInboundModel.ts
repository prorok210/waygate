import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import {
  type InboundFieldErrors,
  XRAY_API_PORT,
  type XrayClientInboundDraft,
  parseStrictPortString,
  resolveNodeOccupiedPorts,
} from './clientInboundsModel';
import { stableJson } from './configSyntax';
import { formatXMuxRangeError } from './nodeNumericValidation';
import { validateManagedAcmeTlsFields } from './tlsCertsModel';
import {
  cloneConfigObject,
  parseShortIdsInput,
  resolveXrayFormValues,
  setNestedConfigField,
  setXhttpDownloadEnabledConfig,
  setXraySecurityModeConfig,
} from './nodeCoreModel';

function normalizeTransport(raw: string): Schemas['ClientTransport'] {
  const s = raw.trim().toLowerCase();
  if (s === 'vision' || s === 'ws' || s === 'grpc' || s === 'httpupgrade') return s;
  return 'xhttp';
}

function normalizeXhttpMode(raw: string): '' | 'auto' | 'packet-up' | 'stream-up' | 'stream-one' {
  const s = raw.trim().toLowerCase();
  if (s === 'auto' || s === 'packet-up' || s === 'stream-up' || s === 'stream-one') return s;
  return 'stream-one';
}

function setOrDeleteStr(target: Record<string, unknown>, key: string, raw: string, lowercase = false): void {
  const trimmed = lowercase ? raw.trim().toLowerCase() : raw.trim();
  if (trimmed) {
    target[key] = trimmed;
  } else {
    delete target[key];
  }
}

export function draftFromPrimaryCoreConfig(
  coreConfig: Record<string, unknown>,
  node?: Schemas['NodeDTO'],
): XrayClientInboundDraft {
  const values = resolveXrayFormValues(node, coreConfig);

  return {
    tag: 'default',
    label: '',
    enabled: true,
    port: String(values.direct_port),
    transport: normalizeTransport(values.client_transport),
    security_mode: values.security_mode,
    behind_sni_mux: values.exit_sni_mux,
    accept_proxy_mode: values.sockopt_accept_proxy_protocol ? 'on' : 'off',
    reality_mode: values.reality_mode === 'external' ? 'external' : 'self_steal',
    reality_sni: values.reality_sni,
    reality_dest: values.reality_dest,
    cover_tls_port: '',
    short_ids: values.short_ids,
    client_fingerprint: values.client_fingerprint,
    spider_x: values.spider_x,
    tls_cert_source: values.tls_cert_source,
    tls_acme_challenge: values.tls_acme_challenge,
    tls_cert_file: values.tls_cert_file,
    tls_key_file: values.tls_key_file,
    tls_sni: values.tls_sni,
    tls_alpn: values.tls_alpn,
    tls_reject_unknown_sni: values.tls_reject_unknown_sni,
    none_listen_addr: values.none_listen_addr,
    cdn_host: values.cdn_host,
    cdn_port: values.cdn_port !== undefined ? String(values.cdn_port) : '',
    xhttp_path: values.xhttp_path,
    xhttp_mode: normalizeXhttpMode(values.xhttp_mode),
    xhttp_host: values.xhttp_host,
    x_padding_bytes: values.x_padding_bytes,
    ws_path: values.ws_path,
    ws_host: values.ws_host,
    grpc_service_name: values.grpc_service_name,
    httpupgrade_path: values.httpupgrade_path,
    httpupgrade_host: values.httpupgrade_host,
    xhttp_download: values.xhttp_download,
  };
}

export function applyPrimaryInboundDraftToCoreConfig(
  coreConfig: Record<string, unknown>,
  draft: XrayClientInboundDraft,
): Record<string, unknown> {
  let next = setXraySecurityModeConfig(cloneConfigObject(coreConfig), draft.security_mode);

  next.client_transport = draft.transport;
  const parsedPort = parseStrictPortString(draft.port);
  if (parsedPort !== null) {
    next.direct_port = parsedPort;
  }

  next.exit_sni_mux = draft.security_mode === 'none' ? false : draft.behind_sni_mux;
  next = setNestedConfigField(next, 'sockopt', 'accept_proxy_protocol', draft.accept_proxy_mode === 'on');

  if (draft.client_fingerprint.trim()) {
    next.client_fingerprint = draft.client_fingerprint.trim();
  }

  if (draft.security_mode === 'reality') {
    next.reality_mode = draft.reality_mode || 'self_steal';
    setOrDeleteStr(next, 'reality_sni', draft.reality_sni, true);
    setOrDeleteStr(next, 'reality_dest', draft.reality_dest);
    const sids = parseShortIdsInput(draft.short_ids.join(', '));
    if (sids.length > 0) {
      next.short_ids = sids;
    } else {
      delete next.short_ids;
    }
    setOrDeleteStr(next, 'spider_x', draft.spider_x);
  } else if (draft.security_mode === 'tls') {
    next.tls_cert_source = draft.tls_cert_source || 'custom';
    if (next.tls_cert_source === 'managed_acme' && draft.tls_acme_challenge) {
      next.tls_acme_challenge = draft.tls_acme_challenge;
    } else {
      delete next.tls_acme_challenge;
    }
    setOrDeleteStr(next, 'tls_cert_file', draft.tls_cert_file);
    setOrDeleteStr(next, 'tls_key_file', draft.tls_key_file);
    setOrDeleteStr(next, 'tls_sni', draft.tls_sni, true);
    if (draft.tls_alpn.length > 0) {
      next.tls_alpn = [...draft.tls_alpn];
    } else {
      delete next.tls_alpn;
    }
    if (draft.tls_reject_unknown_sni) {
      next.tls_reject_unknown_sni = true;
    } else {
      delete next.tls_reject_unknown_sni;
    }
    setOrDeleteStr(next, 'cdn_host', draft.cdn_host);
    const cdnPort = parseStrictPortString(draft.cdn_port);
    if (cdnPort !== null) {
      next.cdn_port = cdnPort;
    } else {
      delete next.cdn_port;
    }
  } else {
    next.none_listen_addr = draft.none_listen_addr;
    setOrDeleteStr(next, 'tls_sni', draft.tls_sni, true);
    if (draft.tls_alpn.length > 0) {
      next.tls_alpn = [...draft.tls_alpn];
    } else {
      delete next.tls_alpn;
    }
    setOrDeleteStr(next, 'cdn_host', draft.cdn_host);
    const cdnPort = parseStrictPortString(draft.cdn_port);
    if (cdnPort !== null) {
      next.cdn_port = cdnPort;
    } else {
      delete next.cdn_port;
    }
  }

  if (draft.transport === 'xhttp') {
    setOrDeleteStr(next, 'xhttp_path', draft.xhttp_path);
    setOrDeleteStr(next, 'xhttp_mode', draft.xhttp_mode);
    setOrDeleteStr(next, 'xhttp_host', draft.xhttp_host);
    setOrDeleteStr(next, 'x_padding_bytes', draft.x_padding_bytes);
    if (draft.xhttp_download.enabled) {
      const dl = draft.xhttp_download;
      next.xhttp_download = {
        enabled: true,
        target_mode: dl.target_mode,
        ...(dl.target_mode === 'node' && dl.node_id ? { node_id: dl.node_id } : {}),
        ...(dl.target_mode === 'explicit' && dl.address.trim() ? { address: dl.address.trim() } : {}),
        ...(dl.port ? { port: dl.port } : {}),
        ...(dl.security ? { security: dl.security } : {}),
        ...(dl.sni.trim() ? { sni: dl.sni.trim() } : {}),
        ...(dl.alpn.length > 0 ? { alpn: [...dl.alpn] } : {}),
        ...(dl.fingerprint.trim() ? { fingerprint: dl.fingerprint.trim() } : {}),
        ...(dl.reality_public_key.trim() ? { reality_public_key: dl.reality_public_key.trim() } : {}),
        ...(dl.reality_short_id.trim() ? { reality_short_id: dl.reality_short_id.trim() } : {}),
        ...(dl.reality_spider_x.trim() ? { reality_spider_x: dl.reality_spider_x.trim() } : {}),
        ...(dl.xhttp_host.trim() ? { xhttp_host: dl.xhttp_host.trim() } : {}),
        ...(dl.xhttp_path.trim() ? { xhttp_path: dl.xhttp_path.trim() } : {}),
        ...(dl.xhttp_mode ? { xhttp_mode: dl.xhttp_mode } : {}),
      };
    } else {
      next = setXhttpDownloadEnabledConfig(next, false);
    }
  } else {
    next = setXhttpDownloadEnabledConfig(next, false);
    if (draft.transport === 'ws') {
      setOrDeleteStr(next, 'ws_path', draft.ws_path);
      setOrDeleteStr(next, 'ws_host', draft.ws_host);
    } else if (draft.transport === 'grpc') {
      setOrDeleteStr(next, 'grpc_service_name', draft.grpc_service_name);
    } else if (draft.transport === 'httpupgrade') {
      setOrDeleteStr(next, 'httpupgrade_path', draft.httpupgrade_path);
      setOrDeleteStr(next, 'httpupgrade_host', draft.httpupgrade_host);
    }
  }

  return next;
}

export function validatePrimaryInboundDraft(params: {
  draft: XrayClientInboundDraft;
  coreConfig: Record<string, unknown>;
  node?: Schemas['NodeDTO'];
  dnsZones?: readonly Schemas['ProviderZoneDTO'][];
  t: TranslateFn;
}): InboundFieldErrors {
  const { draft, coreConfig, node, dnsZones, t } = params;
  const errors: InboundFieldErrors = {};

  const { transitPort, primaryCoverPort, otherInboundPorts, otherCoverPorts } = resolveNodeOccupiedPorts(
    coreConfig,
    node,
  );
  const effectiveCoverPort =
    draft.security_mode === 'reality' && (draft.reality_mode || 'self_steal') === 'self_steal'
      ? primaryCoverPort
      : null;

  const port = parseStrictPortString(draft.port);
  const effectiveListenPort = draft.security_mode === 'none' || draft.behind_sni_mux ? port : 443;
  if (port === null) {
    errors.port = t('cores.xrayForm.inboundsErrPortRange');
  } else if (port === XRAY_API_PORT) {
    errors.port = t('cores.xrayForm.inboundsErrPortApi');
  } else if (port === transitPort || effectiveListenPort === transitPort) {
    errors.port = t('cores.xrayForm.inboundsErrPortTransit', { port: effectiveListenPort ?? port });
  } else if (
    effectiveListenPort !== null &&
    ((effectiveCoverPort !== null && effectiveListenPort === effectiveCoverPort) ||
      otherCoverPorts.has(effectiveListenPort))
  ) {
    errors.port = t('cores.xrayForm.inboundsErrPortCover', { port: effectiveListenPort });
  } else if (effectiveListenPort !== null && otherInboundPorts.has(effectiveListenPort)) {
    errors.port = t('cores.xrayForm.inboundsErrPortDuplicate', { port: effectiveListenPort });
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
    if (draft.tls_cert_source === 'managed_acme') {
      const issue = validateManagedAcmeTlsFields({
        tlsSni: draft.tls_sni,
        challenge: draft.tls_acme_challenge,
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
      if (!draft.tls_cert_file.trim()) errors.tls_cert_file = t('cores.xrayForm.validationTlsCertRequired');
      if (!draft.tls_key_file.trim()) errors.tls_key_file = t('cores.xrayForm.validationTlsKeyRequired');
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

export function isPrimaryInboundEnabled(coreConfig?: Record<string, unknown> | null): boolean {
  return coreConfig?.primary_inbound_enabled !== false;
}

export function setPrimaryInboundEnabledConfig(
  coreConfig: Record<string, unknown>,
  enabled: boolean,
): Record<string, unknown> {
  const next = cloneConfigObject(coreConfig);
  if (enabled) {
    delete next.primary_inbound_enabled;
  } else {
    next.primary_inbound_enabled = false;
  }
  return next;
}

export function isPrimaryInboundStagedDiff(
  coreConfig: Record<string, unknown>,
  savedCoreConfig: Record<string, unknown> | undefined,
  node?: Schemas['NodeDTO'],
): boolean {
  if (!savedCoreConfig) return false;
  const draftEnabled = isPrimaryInboundEnabled(coreConfig);
  const savedEnabled = isPrimaryInboundEnabled(savedCoreConfig);
  if (draftEnabled !== savedEnabled) return true;
  if (!draftEnabled) return false;
  return (
    stableJson(draftFromPrimaryCoreConfig(coreConfig, node)) !==
    stableJson(draftFromPrimaryCoreConfig(savedCoreConfig, node))
  );
}

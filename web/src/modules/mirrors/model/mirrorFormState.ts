import type { MirrorACMEProvider, MirrorListenMode, MirrorTLSMode, NodeDTO } from '@/api/types';
import type {
  CreateMirrorPayload,
  MirrorPreflightPayload,
  MirrorRecordDTO,
  UpdateMirrorPayload,
} from '../api/mirrors.queries';
import {
  type MirrorSettingsDTO,
  getDefaultBoundZone,
  matchDomainToBoundZone,
  resolveEffectiveDefaultTlsMode,
  zoneSelectionKey,
} from './mirrorSettings';
import {
  type MirrorFormValues,
  isACMETLSMode,
  isShared443Mode,
  parseMirrorPort,
  recommendedListenModeForNode,
} from './mirrorValidation';
import { composeMirrorDomain, generateSubdomainLabel } from './subdomainGenerator';

function normalizeACMEProvider(raw?: string): MirrorACMEProvider {
  return raw === 'letsencrypt_staging' ? 'letsencrypt_staging' : 'letsencrypt';
}

export function parseOptionalPositiveInt(raw: string): number | undefined {
  const num = Number.parseInt(raw, 10);
  return Number.isFinite(num) && num > 0 ? num : undefined;
}

export function buildInitialMirrorFormValues(options: {
  mirror: MirrorRecordDTO | null;
  defaultNodeId: number | undefined;
  reverseNodes: readonly NodeDTO[];
  mirrorSettings: MirrorSettingsDTO;
  existingDomains: readonly string[];
}): MirrorFormValues {
  const { mirror, defaultNodeId, reverseNodes, mirrorSettings, existingDomains } = options;
  const activeZones = mirrorSettings.zones.filter((z) => !z.provider_missing);

  if (mirror) {
    const matched = matchDomainToBoundZone(
      mirror.domain,
      activeZones,
      mirror.dns_zone_id,
      mirror.dns_zone_name,
    );
    return {
      node_id: String(mirror.node_id),
      domain_mode: matched ? 'zone' : 'manual',
      selected_zone_key: matched ? zoneSelectionKey(matched.zone) : '',
      subdomain: matched ? matched.subdomain : '',
      dns_zone_id: matched ? matched.zone.zone_id : (mirror.dns_zone_id ?? ''),
      dns_zone_name: matched ? matched.zone.zone_name : (mirror.dns_zone_name ?? ''),
      domain: mirror.domain,
      listen_mode: mirror.listen_mode,
      listen_port: String(mirror.listen_port),
      tls_mode: mirror.tls_mode,
      acme_provider: normalizeACMEProvider(mirror.acme_provider),
      acme_email: mirror.acme_email ?? '',
      dns_provider_id: mirror.dns_provider_id ? String(mirror.dns_provider_id) : '',
      auto_dns: Boolean(mirror.auto_dns),
      dns_proxied: Boolean(mirror.dns_proxied),
      cert_pem: '',
      key_pem: '',
      replaceCert: false,
      enabled: mirror.enabled,
    };
  }

  const initialNode = reverseNodes.find((n) => n.id === defaultNodeId) ?? reverseNodes[0];
  const recommended = recommendedListenModeForNode(initialNode);
  const listenPortNum = Number.parseInt(recommended.listen_port, 10) || 443;
  const defaultZone = getDefaultBoundZone(activeZones);

  if (defaultZone) {
    const generatedSub = generateSubdomainLabel({
      strategy: mirrorSettings.subdomain_strategy,
      prefix: mirrorSettings.subdomain_prefix,
      zoneName: defaultZone.zone_name,
      existingDomains,
    });
    const autoDns = mirrorSettings.default_auto_dns;
    const isCfZone = defaultZone.provider_kind === 'cloudflare';
    const tlsMode = resolveEffectiveDefaultTlsMode(mirrorSettings.default_tls_mode, {
      hasBoundZone: true,
      zoneCanManageTxt: defaultZone.can_manage_txt,
      listenPort: listenPortNum,
      dnsProxied: isCfZone && mirrorSettings.default_dns_proxied,
    });
    const finalPort = tlsMode === 'acme_alpn01' ? '443' : recommended.listen_port;
    const proxied =
      isCfZone && autoDns && tlsMode !== 'acme_alpn01' ? mirrorSettings.default_dns_proxied : false;

    return {
      node_id: initialNode ? String(initialNode.id) : '',
      domain_mode: 'zone',
      selected_zone_key: zoneSelectionKey(defaultZone),
      subdomain: generatedSub,
      dns_zone_id: defaultZone.zone_id,
      dns_zone_name: defaultZone.zone_name,
      domain: composeMirrorDomain(generatedSub, defaultZone.zone_name),
      listen_mode: recommended.listen_mode,
      listen_port: finalPort,
      tls_mode: tlsMode,
      acme_provider: mirrorSettings.default_acme_provider,
      acme_email: mirrorSettings.default_acme_email,
      dns_provider_id: String(defaultZone.dns_provider_id),
      auto_dns: autoDns,
      dns_proxied: proxied,
      cert_pem: '',
      key_pem: '',
      replaceCert: true,
      enabled: true,
    };
  }

  const manualTlsMode = resolveEffectiveDefaultTlsMode(mirrorSettings.default_tls_mode, {
    hasBoundZone: false,
    listenPort: listenPortNum,
    dnsProxied: false,
  });

  return {
    node_id: initialNode ? String(initialNode.id) : '',
    domain_mode: 'manual',
    selected_zone_key: '',
    subdomain: '',
    dns_zone_id: '',
    dns_zone_name: '',
    domain: '',
    listen_mode: recommended.listen_mode,
    listen_port: manualTlsMode === 'acme_alpn01' ? '443' : recommended.listen_port,
    tls_mode: manualTlsMode,
    acme_provider: mirrorSettings.default_acme_provider,
    acme_email: mirrorSettings.default_acme_email,
    dns_provider_id: '',
    auto_dns: false,
    dns_proxied: false,
    cert_pem: '',
    key_pem: '',
    replaceCert: true,
    enabled: true,
  };
}

export function applyMirrorFieldUpdate<K extends keyof MirrorFormValues>(
  prev: MirrorFormValues,
  field: K,
  value: MirrorFormValues[K],
  context: {
    isEdit: boolean;
    listenModeTouched: boolean;
    reverseNodes: readonly NodeDTO[];
    editingMirror: MirrorRecordDTO | null;
  },
): MirrorFormValues {
  const next = { ...prev, [field]: value };
  if (field === 'subdomain') {
    next.domain = composeMirrorDomain(String(value), prev.dns_zone_name);
  }
  if (field === 'node_id' && !context.isEdit) {
    const targetNode = context.reverseNodes.find((n) => String(n.id) === String(value));
    const recommended = recommendedListenModeForNode(targetNode);
    const targetCore = (targetNode?.core_type ?? '').trim().toLowerCase();
    if (!context.listenModeTouched) {
      next.listen_mode = recommended.listen_mode;
      next.listen_port = prev.tls_mode === 'acme_alpn01' ? '443' : recommended.listen_port;
    } else if (targetCore === 'haproxy' && prev.listen_mode === 'agent_sni_mux') {
      next.listen_mode = 'haproxy_sni';
      next.listen_port = '443';
    } else if (targetCore !== 'haproxy' && prev.listen_mode === 'haproxy_sni') {
      next.listen_mode = recommended.listen_mode;
      next.listen_port = prev.tls_mode === 'acme_alpn01' ? '443' : recommended.listen_port;
    }
  }
  if (field === 'listen_mode') {
    const nextListenMode = value as MirrorListenMode;
    if (isShared443Mode(nextListenMode)) {
      next.listen_port = '443';
    } else if (
      !context.isEdit &&
      isShared443Mode(prev.listen_mode) &&
      prev.listen_port === '443' &&
      prev.tls_mode !== 'acme_alpn01'
    ) {
      next.listen_port = '8443';
    }
  }
  if (field === 'tls_mode') {
    const nextMode = value as MirrorTLSMode;
    if (nextMode === 'acme_alpn01') {
      next.listen_port = '443';
      next.dns_proxied = false;
    }
    if (
      nextMode === 'custom_pem' &&
      context.editingMirror &&
      context.editingMirror.tls_mode !== 'custom_pem'
    ) {
      next.replaceCert = true;
    }
  }
  if (field === 'auto_dns' && value === false) {
    next.dns_proxied = false;
  }
  if (field === 'replaceCert' && value === false) {
    next.cert_pem = '';
    next.key_pem = '';
  }
  return next;
}

export function buildMirrorPreflightPayload(
  snapshot: MirrorFormValues,
  excludeMirrorId?: number,
): MirrorPreflightPayload {
  const port = parseMirrorPort(snapshot.listen_port) ?? 443;
  const nodeId = Number.parseInt(snapshot.node_id, 10);
  const dnsProviderId = parseOptionalPositiveInt(snapshot.dns_provider_id);
  const isCustom = !isACMETLSMode(snapshot.tls_mode);
  return {
    node_id: nodeId,
    domain: snapshot.domain.trim(),
    listen_mode: snapshot.listen_mode,
    listen_port: port,
    tls_mode: snapshot.tls_mode,
    ...(excludeMirrorId ? { exclude_mirror_id: excludeMirrorId } : {}),
    ...(isCustom && snapshot.cert_pem.trim() ? { cert_pem: snapshot.cert_pem.trim() } : {}),
    ...(isCustom && snapshot.key_pem.trim() ? { key_pem: snapshot.key_pem.trim() } : {}),
    ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
    ...(snapshot.domain_mode === 'zone' && snapshot.dns_zone_id
      ? { dns_zone_id: snapshot.dns_zone_id, dns_zone_name: snapshot.dns_zone_name }
      : {}),
    auto_dns: snapshot.auto_dns,
  };
}

export function buildMirrorSavePayloads(
  values: MirrorFormValues,
  editingMirror: MirrorRecordDTO | null,
): { create?: CreateMirrorPayload; patch?: UpdateMirrorPayload } {
  const nodeId = Number.parseInt(values.node_id, 10);
  const port = parseMirrorPort(values.listen_port) ?? 443;
  const dnsProviderId = parseOptionalPositiveInt(values.dns_provider_id);
  const isAcme = isACMETLSMode(values.tls_mode);
  const proxied = values.auto_dns && values.tls_mode !== 'acme_alpn01' ? values.dns_proxied : false;
  const zoneFields =
    values.domain_mode === 'zone' && values.dns_zone_name
      ? {
          ...(values.dns_zone_id ? { dns_zone_id: values.dns_zone_id } : {}),
          dns_zone_name: values.dns_zone_name,
        }
      : {};

  if (editingMirror) {
    const clearDnsProvider = Boolean(editingMirror.dns_provider_id) && !dnsProviderId;
    return {
      patch: {
        node_id: nodeId,
        domain: values.domain.trim(),
        listen_mode: values.listen_mode,
        listen_port: port,
        tls_mode: values.tls_mode,
        ...(isAcme
          ? { acme_provider: values.acme_provider, acme_email: values.acme_email.trim() }
          : values.replaceCert && values.cert_pem.trim()
            ? { cert_pem: values.cert_pem, key_pem: values.key_pem }
            : {}),
        ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
        ...(clearDnsProvider ? { clear_dns_provider: true } : {}),
        ...zoneFields,
        auto_dns: values.auto_dns,
        dns_proxied: proxied,
        enabled: values.enabled,
      },
    };
  }

  return {
    create: {
      node_id: nodeId,
      domain: values.domain.trim(),
      listen_mode: values.listen_mode,
      listen_port: port,
      tls_mode: values.tls_mode,
      ...(isAcme
        ? {
            acme_provider: values.acme_provider,
            ...(values.acme_email.trim() ? { acme_email: values.acme_email.trim() } : {}),
          }
        : { cert_pem: values.cert_pem, key_pem: values.key_pem }),
      ...(dnsProviderId ? { dns_provider_id: dnsProviderId } : {}),
      ...zoneFields,
      auto_dns: values.auto_dns,
      dns_proxied: proxied,
      enabled: values.enabled,
    },
  };
}

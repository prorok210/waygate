import type { SingboxInboundConfig } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { XRAY_API_PORT, isDomainHostname } from './clientInboundsModel';
import { isRecord } from './nodeCoreModel';
import { SINGBOX_CLASH_API_PORT } from './transitInboundsModel';

const PORT_DIGITS_RE = /^[1-9][0-9]{0,4}$/;
const IPV4_PART_RE = /^(?:0|[1-9][0-9]{0,2})$/;

function isValidIPv4Literal(host: string): boolean {
  const parts = host.split('.');
  if (parts.length !== 4) return false;
  return parts.every((p) => IPV4_PART_RE.test(p) && Number(p) <= 255);
}

function isValidIPv6Literal(host: string): boolean {
  if (!host.includes(':') || host.includes('%') || /[^0-9a-fA-F:.]/.test(host)) {
    return false;
  }
  const halves = host.split('::');
  if (halves.length > 2) return false;
  return true;
}

export function isValidRealityHostPort(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed || /[ \t\r\n/\\@?#]/.test(trimmed) || trimmed.includes('://')) {
    return false;
  }
  let host = '';
  let portStr = '';
  if (trimmed.startsWith('[')) {
    const closeIdx = trimmed.indexOf(']:');
    if (closeIdx <= 1) return false;
    host = trimmed.slice(1, closeIdx);
    portStr = trimmed.slice(closeIdx + 2);
    if (!isValidIPv6Literal(host)) return false;
  } else {
    const colonIdx = trimmed.lastIndexOf(':');
    if (colonIdx <= 0 || trimmed.indexOf(':') !== colonIdx) return false;
    host = trimmed.slice(0, colonIdx);
    portStr = trimmed.slice(colonIdx + 1);
    if (!isDomainHostname(host) && !isValidIPv4Literal(host)) return false;
  }
  if (!PORT_DIGITS_RE.test(portStr)) return false;
  const port = Number(portStr);
  return Number.isInteger(port) && port >= 1 && port <= 65535;
}

function findEnabledSingboxInboundCollision(
  port: number,
  clientInbounds: readonly SingboxInboundConfig[],
  coreConfig: Record<string, unknown>,
): boolean {
  for (const ib of clientInbounds) {
    const p = ib.protocol.trim().toLowerCase();
    const isTcp = p !== 'hysteria2' && p !== 'tuic';
    if (ib.enabled !== false && isTcp && ib.port === port) {
      return true;
    }
  }
  if (Array.isArray(coreConfig.transit_inbounds)) {
    for (const tin of coreConfig.transit_inbounds) {
      if (isRecord(tin) && tin.enabled !== false && tin.port === port) {
        return true;
      }
    }
  }
  return false;
}

export function formatSingboxCoverTlsPortError(
  port: number,
  params: {
    realityMode: 'self_steal' | 'external';
    transitPort: number;
    clientInbounds: readonly SingboxInboundConfig[];
    coreConfig: Record<string, unknown>;
  },
  t: TranslateFn,
): string | undefined {
  if (params.realityMode === 'external' || port === 0) {
    return undefined;
  }
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    return t('cores.singboxForm.validationCoverTlsPortRange');
  }
  if (port === XRAY_API_PORT || port === SINGBOX_CLASH_API_PORT) {
    return t('cores.singboxForm.validationCoverTlsPortApiCollision', { port });
  }
  if (port === params.transitPort) {
    return t('cores.singboxForm.validationCoverTlsPortCollision', { port });
  }
  if (findEnabledSingboxInboundCollision(port, params.clientInbounds, params.coreConfig)) {
    return t('cores.singboxForm.validationCoverTlsPortCollision', { port });
  }
  return undefined;
}

export function validateSingboxNodeReality(
  params: {
    reality_mode: 'self_steal' | 'external';
    reality_sni: string;
    reality_dest: string;
    cover_tls_port: number;
    transit_port: number;
  },
  clientInbounds: readonly SingboxInboundConfig[],
  coreConfig: Record<string, unknown>,
  t: TranslateFn,
): string | null {
  const sni = params.reality_sni.trim();
  if (sni && !isDomainHostname(sni)) {
    return t('cores.singboxForm.validationRealitySni');
  }
  if (params.reality_mode === 'external') {
    const dest = params.reality_dest.trim();
    if (dest && !isValidRealityHostPort(dest)) {
      return t('cores.singboxForm.validationRealityDest');
    }
    return null;
  }
  const coverErr = formatSingboxCoverTlsPortError(
    params.cover_tls_port,
    {
      realityMode: params.reality_mode,
      transitPort: params.transit_port,
      clientInbounds,
      coreConfig,
    },
    t,
  );
  return coverErr ?? null;
}

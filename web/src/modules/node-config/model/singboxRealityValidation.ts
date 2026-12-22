import type { Schemas } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { XRAY_API_PORT, isDomainHostname } from './clientInboundsModel';
import { isRecord } from './nodeCoreModel';
import { isValidIPv6Syntax, parseIPv4Octets } from '@/modules/nodes';

export const SINGBOX_CLASH_API_PORT = 9090;

const PORT_DIGITS_RE = /^[1-9][0-9]{0,4}$/;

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
    if (!isValidIPv6Syntax(host)) return false;
  } else {
    const colonIdx = trimmed.lastIndexOf(':');
    if (colonIdx <= 0 || trimmed.indexOf(':') !== colonIdx) return false;
    host = trimmed.slice(0, colonIdx);
    portStr = trimmed.slice(colonIdx + 1);
    if (!isDomainHostname(host) && !parseIPv4Octets(host)) return false;
  }
  if (!PORT_DIGITS_RE.test(portStr)) return false;
  const port = Number(portStr);
  return Number.isInteger(port) && port >= 1 && port <= 65535;
}

function findEnabledSingboxInboundCollision(
  port: number,
  clientInbounds: readonly Schemas['SingboxInboundConfig'][],
  coreConfig: Record<string, unknown>,
): boolean {
  if (clientInbounds.length === 0) {
    if (port === 443) {
      return true;
    }
  } else {
    for (const ib of clientInbounds) {
      const p = ib.protocol.trim().toLowerCase();
      const isTcp = p !== 'hysteria2' && p !== 'tuic';
      if (ib.enabled !== false && isTcp && ib.port === port) {
        return true;
      }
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

export function formatSingboxRealitySniError(sni: string, t: TranslateFn): string | undefined {
  const trimmed = sni.trim();
  if (trimmed && !isDomainHostname(trimmed)) {
    return t('cores.singboxForm.validationRealitySni');
  }
  return undefined;
}

export function formatSingboxRealityDestError(
  dest: string,
  realityMode: 'self_steal' | 'external',
  t: TranslateFn,
): string | undefined {
  if (realityMode !== 'external') {
    return undefined;
  }
  const trimmed = dest.trim();
  if (trimmed && !isValidRealityHostPort(trimmed)) {
    return t('cores.singboxForm.validationRealityDest');
  }
  return undefined;
}

export function formatSingboxCoverTlsPortError(
  port: number,
  params: {
    realityMode: 'self_steal' | 'external';
    transitPort: number;
    clientInbounds: readonly Schemas['SingboxInboundConfig'][];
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
  clientInbounds: readonly Schemas['SingboxInboundConfig'][],
  coreConfig: Record<string, unknown>,
  t: TranslateFn,
): string | null {
  const sniErr = formatSingboxRealitySniError(params.reality_sni, t);
  if (sniErr) {
    return sniErr;
  }
  if (params.reality_mode === 'external') {
    return formatSingboxRealityDestError(params.reality_dest, params.reality_mode, t) ?? null;
  }
  return (
    formatSingboxCoverTlsPortError(
      params.cover_tls_port,
      {
        realityMode: params.reality_mode,
        transitPort: params.transit_port,
        clientInbounds,
        coreConfig,
      },
      t,
    ) ?? null
  );
}

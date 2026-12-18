import {
  MAX_PORT,
  MAX_XMUX_KEEPALIVE_SEC,
  MAX_XMUX_RANGE_VALUE,
  isValidKeepAliveSeconds,
  validateXMuxRangeString,
} from '@/common/numericInput';
import type { TranslateFn } from '@/i18n';
import { XRAY_API_PORT } from './clientInboundsModel';
import { isRecord } from './nodeCoreModel';

export function formatXMuxRangeError(
  raw: string,
  t: TranslateFn,
  allowTrailingDash = false,
): string | undefined {
  if (!raw) return undefined;
  if (allowTrailingDash && /^\d+-$/.test(raw)) return undefined;
  const code = validateXMuxRangeString(raw);
  if (!code) return undefined;
  if (code === 'order') return t('cores.xrayForm.validationRangeOrder');
  if (code === 'bounds') {
    return t('cores.xrayForm.validationRangeBounds', { max: String(MAX_XMUX_RANGE_VALUE) });
  }
  return t('cores.xrayForm.validationRangeFormat');
}

export function formatKeepAliveError(raw: string, t: TranslateFn): string | undefined {
  if (!raw) return undefined;
  if (!isValidKeepAliveSeconds(raw)) {
    return t('cores.xrayForm.validationKeepAliveBounds', { max: String(MAX_XMUX_KEEPALIVE_SEC) });
  }
  return undefined;
}

export function formatNodePortError(
  port: number,
  t: TranslateFn,
  options?: { forbidApiPort?: boolean },
): string | undefined {
  if (!Number.isSafeInteger(port) || port < 1 || port > MAX_PORT) {
    return t('cores.xrayForm.inboundsErrPortRange');
  }
  if (options?.forbidApiPort && port === XRAY_API_PORT) {
    return t('cores.xrayForm.inboundsErrPortApi');
  }
  return undefined;
}

export function findXrayNumericValidationError(
  coreConfig: Record<string, unknown>,
  t: TranslateFn,
): string | null {
  if (coreConfig.transit_port !== undefined) {
    const tp = typeof coreConfig.transit_port === 'number' ? coreConfig.transit_port : Number.NaN;
    const err = formatNodePortError(tp, t, { forbidApiPort: true });
    if (err) return `${t('cores.xrayForm.transitPort')}: ${err}`;
  }
  if (coreConfig.cover_tls_port !== undefined) {
    const cp = typeof coreConfig.cover_tls_port === 'number' ? coreConfig.cover_tls_port : Number.NaN;
    const err = formatNodePortError(cp, t, { forbidApiPort: true });
    if (err) return `${t('cores.xrayForm.coverTlsPort')}: ${err}`;
  }
  if (coreConfig.transit_cdn_port !== undefined && coreConfig.transit_cdn_port !== 0) {
    const tcp = typeof coreConfig.transit_cdn_port === 'number' ? coreConfig.transit_cdn_port : Number.NaN;
    const err = formatNodePortError(tcp, t);
    if (err) return `${t('cores.xrayForm.transitCdnPort')}: ${err}`;
  }
  if (typeof coreConfig.x_padding_bytes === 'string' && coreConfig.x_padding_bytes !== '') {
    const err = formatXMuxRangeError(coreConfig.x_padding_bytes, t);
    if (err) return `${t('cores.xrayForm.xPaddingBytes')}: ${err}`;
  }

  const xmux = isRecord(coreConfig.xmux) ? coreConfig.xmux : null;
  if (xmux) {
    if (xmux.h_keep_alive_period !== undefined) {
      const val =
        typeof xmux.h_keep_alive_period === 'number' && Number.isFinite(xmux.h_keep_alive_period)
          ? String(Math.trunc(xmux.h_keep_alive_period))
          : 'invalid';
      const err = formatKeepAliveError(val, t);
      if (err) return `${t('cores.xrayForm.xmuxKeepAlivePeriod')}: ${err}`;
    }
    if (typeof xmux.max_concurrency === 'string' && xmux.max_concurrency !== '') {
      const err = formatXMuxRangeError(xmux.max_concurrency, t);
      if (err) return `${t('cores.xrayForm.xmuxMaxConcurrency')}: ${err}`;
    }
    if (typeof xmux.max_connections === 'string' && xmux.max_connections !== '') {
      const err = formatXMuxRangeError(xmux.max_connections, t);
      if (err) return `${t('cores.xrayForm.xmuxMaxConnections')}: ${err}`;
    }
  }

  const sockopt = isRecord(coreConfig.sockopt) ? coreConfig.sockopt : null;
  if (sockopt && sockopt.tcp_keep_alive_interval !== undefined) {
    const val =
      typeof sockopt.tcp_keep_alive_interval === 'number' && Number.isFinite(sockopt.tcp_keep_alive_interval)
        ? String(Math.trunc(sockopt.tcp_keep_alive_interval))
        : 'invalid';
    const err = formatKeepAliveError(val, t);
    if (err) return `${t('cores.xrayForm.sockoptKeepAliveInterval')}: ${err}`;
  }

  return null;
}

export function findHAProxyNumericValidationError(
  coreConfig: Record<string, unknown>,
  t: TranslateFn,
): string | null {
  if (coreConfig.default_listen_port !== undefined) {
    const p =
      typeof coreConfig.default_listen_port === 'number' ? coreConfig.default_listen_port : Number.NaN;
    if (!Number.isSafeInteger(p) || p < 1 || p > MAX_PORT) {
      return `${t('cores.haproxyForm.defaultListenPort')}: ${t('cores.xrayForm.inboundsErrPortRange')}`;
    }
  }
  const positiveFields: Array<{ key: string; label: string }> = [
    { key: 'maxconn', label: t('cores.haproxyForm.maxconn') },
    { key: 'timeout_connect_ms', label: t('cores.haproxyForm.timeoutConnectMs') },
    { key: 'timeout_client_sec', label: t('cores.haproxyForm.timeoutClientSec') },
    { key: 'timeout_server_sec', label: t('cores.haproxyForm.timeoutServerSec') },
    { key: 'timeout_tunnel_sec', label: t('cores.haproxyForm.timeoutTunnelSec') },
  ];
  for (const field of positiveFields) {
    const raw = coreConfig[field.key];
    if (raw !== undefined) {
      if (typeof raw !== 'number' || !Number.isSafeInteger(raw) || raw < 1) {
        return `${field.label}: ${t('cores.haproxyForm.validationPositiveInt')}`;
      }
    }
  }
  return null;
}

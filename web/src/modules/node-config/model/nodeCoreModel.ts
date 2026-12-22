import type { ChainDTO, CoreSpecDTO, NodeConfigMode, NodeDTO } from '@/api/types';
import { resolveNodeClientInbound } from '@/modules/chains';
import { resolveXraySecurityValues, type XraySecurityResolvedConfig } from './xraySecurityModel';
import { resolveXrayTransitValues, type XrayTransitResolvedConfig } from './xrayTransitModel';

export {
  XRAY_ALPN_OPTIONS,
  findXraySecurityValidationCode,
  normalizeXraySecurityMode,
  resolveXraySecurityValues,
  setXhttpDownloadEnabledConfig,
  setXhttpDownloadTargetModeConfig,
  setXraySecurityModeConfig,
  toggleAlpnList,
  updateXhttpDownloadFieldConfig,
  type XrayAlpnToken,
  type XrayDownloadSecurityOption,
  type XraySecurityResolvedConfig,
  type XraySecurityValidationCode,
  type XraySplitDownloadValues,
} from './xraySecurityModel';
export {
  findXrayTransitValidationCode,
  normalizeXrayTransitTransport,
  resolveXrayTransitValues,
  setXrayTransitSecurityModeConfig,
  type XrayTransitResolvedConfig,
  type XrayTransitTransport,
  type XrayTransitValidationCode,
} from './xrayTransitModel';

export interface JsonParseResult {
  ok: boolean;
  value?: Record<string, unknown>;
  error?: string;
}

export interface JsonFormatResult {
  ok: boolean;
  formatted?: string;
  error?: string;
}

export interface ActiveHAProxyRoute {
  chainId: number;
  chainName: string;
  chainLabel: string;
  entryPort: number;
  targetPort?: number;
  clientInboundTag?: string;
  downstreamSni: string | null;
  targetNodeName: string;
  transitFamily: string;
  terminatingNodeName: string | null;
}

export interface HAProxyResolvedConfig {
  bind_ipv4: boolean;
  bind_ipv6: boolean;
  default_listen_port: number;
  sni_routing_mode: 'auto' | 'always' | 'off';
  send_proxy_v2: boolean;
  tcpka: boolean;
  splice_auto: boolean;
  dontlognull: boolean;
  tcplog: boolean;
  maxconn: number;
  timeout_connect_ms: number;
  timeout_client_sec: number;
  timeout_server_sec: number;
  timeout_tunnel_sec: number;
}

export interface XrayResolvedConfig extends XraySecurityResolvedConfig, XrayTransitResolvedConfig {
  client_transport: string;
  client_fingerprint: string;
  spider_x: string;
  xhttp_path: string;
  xhttp_mode: string;
  x_padding_bytes: string;
  ws_path: string;
  ws_host: string;
  grpc_service_name: string;
  httpupgrade_path: string;
  httpupgrade_host: string;
  reality_mode: string;
  reality_sni: string;
  reality_dest: string;
  cover_tls_port: number;
  short_ids: string[];
  exit_sni_mux: boolean;
  direct_port: number;
  xmux_h_keep_alive_period: string;
  xmux_max_concurrency: string;
  xmux_max_connections: string;
  sockopt_tcp_keep_alive_interval: string;
  sockopt_tcp_fast_open: boolean;
  sockopt_accept_proxy_protocol: boolean;
  domain_strategy: string;
  sniffing_enabled: string;
  sniffing_dest_override: string[];
  sniffing_route_only: boolean;
  block_private_ips: string;
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function cloneConfigObject(
  input: Record<string, unknown> | null | undefined,
): Record<string, unknown> {
  if (!isRecord(input)) {
    return {};
  }
  try {
    return JSON.parse(JSON.stringify(input)) as Record<string, unknown>;
  } catch {
    return { ...input };
  }
}

export function resolveCoreSpec(coreType: string, cores?: readonly CoreSpecDTO[]): CoreSpecDTO | undefined {
  return cores?.find((c) => c.type === coreType);
}

export function resolveRenderedFilename(coreType: string, cores?: readonly CoreSpecDTO[]): string {
  const fmt = resolveCoreSpec(coreType, cores)?.config_format;
  if (fmt === 'haproxy' || coreType === 'haproxy') {
    return 'haproxy.cfg';
  }
  if (fmt === 'json' || coreType === 'xray') {
    return 'config.json';
  }
  return fmt ? `config.${fmt}` : 'config.txt';
}

export function isJsonEditorMode(
  coreType: string,
  configMode: NodeConfigMode,
  cores?: readonly CoreSpecDTO[],
): boolean {
  if (configMode === 'managed') {
    return true;
  }
  const spec = resolveCoreSpec(coreType, cores);
  if (configMode === 'template') {
    const fmt = spec?.template_format ?? (coreType === 'haproxy' ? 'haproxy' : 'json');
    return fmt === 'json';
  }
  const fmt = spec?.config_format ?? (coreType === 'haproxy' ? 'haproxy' : 'json');
  return fmt === 'json';
}

export function parseCoreConfigJsonText(text: string): JsonParseResult {
  const trimmed = text.trim();
  if (!trimmed) {
    return { ok: false, error: 'JSON payload cannot be empty.' };
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!isRecord(parsed)) {
      return { ok: false, error: 'Root value must be a JSON object ({...}).' };
    }
    return { ok: true, value: parsed };
  } catch (err) {
    const message = err instanceof Error ? err.message : 'Invalid JSON syntax';
    return { ok: false, error: message };
  }
}

export function formatJsonText(text: string): JsonFormatResult {
  const parsed = parseCoreConfigJsonText(text);
  if (!parsed.ok || !parsed.value) {
    return { ok: false, error: parsed.error };
  }
  return { ok: true, formatted: JSON.stringify(parsed.value, null, 2) };
}

export function stringifyCoreConfig(config: Record<string, unknown>): string {
  return JSON.stringify(config, null, 2);
}

export function hasRedactedSecrets(text: string): boolean {
  return text.includes('[REDACTED]') || text.includes('***REDACTED***');
}

function asString(val: unknown, fallback = ''): string {
  return typeof val === 'string' ? val : fallback;
}

function asBoolean(val: unknown, fallback: boolean): boolean {
  return typeof val === 'boolean' ? val : fallback;
}

function asNumber(val: unknown, fallback: number): number {
  return typeof val === 'number' && Number.isFinite(val) ? val : fallback;
}

function asOptionalIntString(val: unknown): string {
  return typeof val === 'number' && Number.isFinite(val) ? String(Math.trunc(val)) : '';
}

function asStringArray(val: unknown): string[] {
  if (!Array.isArray(val)) return [];
  return val.filter((item): item is string => typeof item === 'string');
}

function normalizeTriToggle(val: unknown): string {
  if (typeof val === 'boolean') return val ? 'true' : 'false';
  const raw = asString(val, 'auto').toLowerCase();
  if (raw === 'true' || raw === 'on') return 'true';
  if (raw === 'false' || raw === 'off') return 'false';
  return 'auto';
}

export function resolveXrayFormValues(
  node: NodeDTO | undefined,
  coreConfig: Record<string, unknown>,
): XrayResolvedConfig {
  const xmux = isRecord(coreConfig.xmux) ? coreConfig.xmux : {};
  const sockopt = isRecord(coreConfig.sockopt) ? coreConfig.sockopt : {};
  const sniffing = isRecord(coreConfig.sniffing) ? coreConfig.sniffing : {};
  const rawShortIds = asStringArray(coreConfig.short_ids);
  const shortIds =
    rawShortIds.length > 0 ? rawShortIds : node?.reality_short_id ? [node.reality_short_id] : [];

  return {
    ...resolveXraySecurityValues(coreConfig),
    ...resolveXrayTransitValues(node, coreConfig),
    client_transport: asString(coreConfig.client_transport, node?.client_transport || 'xhttp'),
    client_fingerprint: asString(coreConfig.client_fingerprint, 'firefox') || 'firefox',
    spider_x: asString(coreConfig.spider_x, '/'),
    xhttp_path: asString(coreConfig.xhttp_path, '/xhttp'),
    xhttp_mode: asString(coreConfig.xhttp_mode, 'stream-one'),
    x_padding_bytes: asString(coreConfig.x_padding_bytes, '100-1000'),
    ws_path: asString(coreConfig.ws_path, '/ws'),
    ws_host: asString(coreConfig.ws_host, ''),
    grpc_service_name: asString(coreConfig.grpc_service_name, 'waygate'),
    httpupgrade_path: asString(coreConfig.httpupgrade_path, '/httpupgrade'),
    httpupgrade_host: asString(coreConfig.httpupgrade_host, ''),
    reality_mode: asString(coreConfig.reality_mode, node?.reality_mode || 'self_steal'),
    reality_sni: asString(coreConfig.reality_sni, node?.reality_sni || ''),
    reality_dest: asString(coreConfig.reality_dest, node?.reality_dest || ''),
    cover_tls_port: asNumber(coreConfig.cover_tls_port, node?.cover_tls_port || 9443),
    short_ids: shortIds,
    exit_sni_mux: asBoolean(coreConfig.exit_sni_mux, node?.exit_sni_mux ?? false),
    direct_port: asNumber(coreConfig.direct_port, node?.direct_port || 8443),
    xmux_h_keep_alive_period: asOptionalIntString(xmux.h_keep_alive_period),
    xmux_max_concurrency: asString(xmux.max_concurrency, ''),
    xmux_max_connections: asString(xmux.max_connections, ''),
    sockopt_tcp_keep_alive_interval: asOptionalIntString(sockopt.tcp_keep_alive_interval),
    sockopt_tcp_fast_open: asBoolean(sockopt.tcp_fast_open, false),
    sockopt_accept_proxy_protocol: asBoolean(sockopt.accept_proxy_protocol, false),
    domain_strategy: asString(coreConfig.domain_strategy, 'auto') || 'auto',
    sniffing_enabled: normalizeTriToggle(sniffing.enabled),
    sniffing_dest_override: asStringArray(sniffing.dest_override),
    sniffing_route_only: asBoolean(sniffing.route_only, false),
    block_private_ips: normalizeTriToggle(coreConfig.block_private_ips),
  };
}

export function resolveHAProxyFormValues(coreConfig: Record<string, unknown>): HAProxyResolvedConfig {
  const sniRaw = asString(coreConfig.sni_routing_mode, 'auto').toLowerCase();
  const sniMode = sniRaw === 'always' || sniRaw === 'off' || sniRaw === 'auto' ? sniRaw : 'auto';

  return {
    bind_ipv4: asBoolean(coreConfig.bind_ipv4, true),
    bind_ipv6: asBoolean(coreConfig.bind_ipv6, true),
    default_listen_port: asNumber(coreConfig.default_listen_port, 443),
    sni_routing_mode: sniMode,
    send_proxy_v2: asBoolean(coreConfig.send_proxy_v2, false),
    tcpka: asBoolean(coreConfig.tcpka, true),
    splice_auto: asBoolean(coreConfig.splice_auto, true),
    dontlognull: asBoolean(coreConfig.dontlognull, true),
    tcplog: asBoolean(coreConfig.tcplog, false),
    maxconn: asNumber(coreConfig.maxconn, 4096),
    timeout_connect_ms: asNumber(coreConfig.timeout_connect_ms, 5000),
    timeout_client_sec: asNumber(coreConfig.timeout_client_sec, 300),
    timeout_server_sec: asNumber(coreConfig.timeout_server_sec, 300),
    timeout_tunnel_sec: asNumber(coreConfig.timeout_tunnel_sec, 3600),
  };
}

export function updateTopConfigField(
  config: Record<string, unknown>,
  key: string,
  value: unknown,
): Record<string, unknown> {
  const next = cloneConfigObject(config);
  if (value === undefined || value === '') {
    delete next[key];
  } else {
    next[key] = value;
  }
  return next;
}

export function setNestedConfigField(
  config: Record<string, unknown>,
  groupKey: string,
  fieldKey: string,
  value: unknown,
): Record<string, unknown> {
  const next = cloneConfigObject(config);
  const group = isRecord(next[groupKey]) ? { ...next[groupKey] } : {};
  if (value === undefined || value === '' || (Array.isArray(value) && value.length === 0)) {
    delete group[fieldKey];
  } else {
    group[fieldKey] = value;
  }
  if (Object.keys(group).length === 0) {
    delete next[groupKey];
  } else {
    next[groupKey] = group;
  }
  return next;
}

export function parseShortIdsInput(raw: string): string[] {
  return raw
    .split(/[,\s]+/)
    .map((part) => part.trim())
    .filter(Boolean);
}

export function parseOptionalInt(raw: string): number | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  if (!/^-?\d+$/.test(trimmed)) return undefined;
  const num = Number.parseInt(trimmed, 10);
  return Number.isSafeInteger(num) ? num : undefined;
}

export function parseSniMapFromHAProxyRendered(renderedConfig?: string): Map<number, string> {
  const map = new Map<number, string>();
  if (!renderedConfig) return map;
  const regex = /use_backend\s+bk_chain_(\d+)\s+if\s+\{\s*req\.ssl_sni\s+-i\s+([^\s}]+)\s*\}/g;
  let match: RegExpExecArray | null = regex.exec(renderedConfig);
  while (match !== null) {
    const chainId = Number.parseInt(match[1] ?? '', 10);
    if (Number.isFinite(chainId) && match[2]) {
      map.set(chainId, match[2]);
    }
    match = regex.exec(renderedConfig);
  }
  return map;
}

function findTerminatingNodeHop(
  sortedHops: ChainDTO['hops'],
  startIdx: number,
  nodeMap: Map<number, NodeDTO>,
): ChainDTO['hops'][number] | null {
  for (let i = startIdx; i < sortedHops.length; i += 1) {
    const h = sortedHops[i];
    if (!h || h.kind !== 'node' || !h.node_id) {
      continue;
    }
    const matched = nodeMap.get(h.node_id);
    if (!matched || matched.core_type !== 'haproxy') {
      return h;
    }
  }
  return null;
}

function buildSingleHAProxyRoute(params: {
  chain: ChainDTO;
  nodeId: number;
  defaultListenPort: number;
  sniFromRendered: Map<number, string>;
  nodeMap: Map<number, NodeDTO>;
}): ActiveHAProxyRoute | null {
  const { chain, nodeId, defaultListenPort, sniFromRendered, nodeMap } = params;
  if (!chain.enabled || chain.egress_mode === 'blackhole') {
    return null;
  }
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const hopIdx = sortedHops.findIndex((h) => h.kind === 'node' && h.node_id !== null && h.node_id === nodeId);
  if (hopIdx < 0 || hopIdx + 1 >= sortedHops.length) {
    return null;
  }
  const nextHop = sortedHops[hopIdx + 1]!;
  const entryPort = chain.entry_port > 0 ? chain.entry_port : defaultListenPort || 443;
  const termHop = findTerminatingNodeHop(sortedHops, hopIdx + 1, nodeMap);
  const termNode = termHop?.node_id ? nodeMap.get(termHop.node_id) : undefined;
  const inboundTag = (chain.client_inbound_tag ?? '').trim();
  const termInbound = termNode ? resolveNodeClientInbound(termNode, inboundTag) : null;
  const downstreamSni =
    sniFromRendered.get(chain.id) ?? (termInbound?.sni?.trim() || termNode?.reality_sni || null);

  const nextNode = nextHop.kind === 'node' && nextHop.node_id ? nodeMap.get(nextHop.node_id) : undefined;
  const targetPort =
    nextNode && nextNode.core_type !== 'haproxy' && inboundTag && termInbound && termInbound.listen_port > 0
      ? termInbound.listen_port
      : undefined;

  const targetNodeName =
    nextHop.kind === 'node'
      ? nextHop.node_name || `#${nextHop.node_id ?? '?'}`
      : nextHop.gateway_name || `#${nextHop.gateway_id ?? '?'}`;

  return {
    chainId: chain.id,
    chainName: chain.name,
    chainLabel: chain.label,
    entryPort,
    targetPort,
    clientInboundTag: inboundTag || undefined,
    downstreamSni,
    targetNodeName,
    transitFamily: nextHop.transit_family || 'auto',
    terminatingNodeName: termHop?.node_name || null,
  };
}

export function computeActiveHAProxyRoutes(params: {
  nodeId: number;
  chains: readonly ChainDTO[];
  defaultListenPort: number;
  renderedConfig?: string;
  nodes?: readonly NodeDTO[];
}): ActiveHAProxyRoute[] {
  const { nodeId, chains, defaultListenPort, renderedConfig, nodes } = params;
  const sniFromRendered = parseSniMapFromHAProxyRendered(renderedConfig);
  const nodeMap = new Map<number, NodeDTO>();
  for (const item of nodes ?? []) {
    nodeMap.set(item.id, item);
  }

  const routes: ActiveHAProxyRoute[] = [];
  for (const chain of chains) {
    const route = buildSingleHAProxyRoute({
      chain,
      nodeId,
      defaultListenPort,
      sniFromRendered,
      nodeMap,
    });
    if (route) {
      routes.push(route);
    }
  }

  return routes.sort((a, b) => a.entryPort - b.entryPort || a.chainId - b.chainId);
}

import type {
  ChainDTO,
  CoreSpecDTO,
  NodeConfigMode,
  NodeConfigUpdateInput,
  NodeDTO
} from "../api/types";

export type CoreSubTab = "form" | "editor";
export type CorePreviewMode = "editor" | "rendered" | "deployed" | "diff";
export type DiffLayoutMode = "unified" | "split";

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
  downstreamSni: string | null;
  targetNodeName: string;
  transitFamily: string;
  terminatingNodeName: string | null;
}

export interface DiffLine {
  kind: "context" | "add" | "remove";
  oldLine: number | null;
  newLine: number | null;
  text: string;
}

export interface DiffSplitRow {
  left: DiffLine | null;
  right: DiffLine | null;
}

export interface DiffResult {
  lines: DiffLine[];
  addedCount: number;
  removedCount: number;
  unchangedCount: number;
  identical: boolean;
}

export interface HAProxyResolvedConfig {
  bind_ipv4: boolean;
  bind_ipv6: boolean;
  default_listen_port: number;
  sni_routing_mode: "auto" | "always" | "off";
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

export interface XrayResolvedConfig {
  client_transport: string;
  transit_transport: string;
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
  transit_port: number;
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
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function cloneConfigObject(
  input: Record<string, unknown> | null | undefined
): Record<string, unknown> {
  if (!isRecord(input)) {
    return {};
  }
  return JSON.parse(JSON.stringify(input)) as Record<string, unknown>;
}

export function resolveCoreSpec(
  coreType: string,
  cores?: CoreSpecDTO[]
): CoreSpecDTO | undefined {
  return cores?.find((c) => c.type === coreType);
}

export function resolveCoreDisplayName(coreType: string, cores?: CoreSpecDTO[]): string {
  const spec = resolveCoreSpec(coreType, cores);
  if (spec?.display_name) {
    return spec.display_name;
  }
  if (coreType === "xray") {
    return "Xray (VLESS)";
  }
  if (coreType === "haproxy") {
    return "HAProxy (L4)";
  }
  return coreType || "unknown";
}

export function resolveRenderedFilename(coreType: string, cores?: CoreSpecDTO[]): string {
  const fmt = resolveCoreSpec(coreType, cores)?.config_format;
  if (fmt === "haproxy" || coreType === "haproxy") {
    return "haproxy.cfg";
  }
  if (fmt === "json" || coreType === "xray") {
    return "config.json";
  }
  return fmt ? `config.${fmt}` : "config.txt";
}

export function isJsonEditorMode(
  coreType: string,
  configMode: NodeConfigMode,
  cores?: CoreSpecDTO[]
): boolean {
  if (configMode === "managed") {
    return true;
  }
  const spec = resolveCoreSpec(coreType, cores);
  if (configMode === "template") {
    const fmt = spec?.template_format ?? "json";
    return fmt === "json";
  }
  const fmt = spec?.config_format ?? (coreType === "haproxy" ? "haproxy" : "json");
  return fmt === "json";
}

export function parseCoreConfigJsonText(text: string): JsonParseResult {
  const trimmed = text.trim();
  if (!trimmed) {
    return { ok: false, error: "JSON payload cannot be empty." };
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!isRecord(parsed)) {
      return { ok: false, error: "Root value must be a JSON object ({...})." };
    }
    return { ok: true, value: parsed };
  } catch (err) {
    const message = err instanceof Error ? err.message : "Invalid JSON syntax";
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

function asString(val: unknown, fallback = ""): string {
  return typeof val === "string" ? val : fallback;
}

function asBoolean(val: unknown, fallback: boolean): boolean {
  return typeof val === "boolean" ? val : fallback;
}

function asNumber(val: unknown, fallback: number): number {
  return typeof val === "number" && Number.isFinite(val) ? val : fallback;
}

function asOptionalIntString(val: unknown): string {
  return typeof val === "number" && Number.isFinite(val) ? String(Math.trunc(val)) : "";
}

function asStringArray(val: unknown): string[] {
  if (!Array.isArray(val)) {
    return [];
  }
  return val.filter((item): item is string => typeof item === "string");
}

function normalizeSniffingToggle(val: unknown): string {
  const raw = asString(val, "auto").toLowerCase();
  if (raw === "true" || raw === "on") {
    return "true";
  }
  if (raw === "false" || raw === "off") {
    return "false";
  }
  return "auto";
}

export function buildInitialXrayCoreConfig(
  node: NodeDTO,
  rawConfig?: Record<string, unknown> | null
): Record<string, unknown> {
  const base = cloneConfigObject(rawConfig ?? node.core_config);
  const shortIds = asStringArray(base.short_ids);
  if (shortIds.length === 0 && node.reality_short_id) {
    base.short_ids = [node.reality_short_id];
  }
  return {
    client_transport: asString(base.client_transport, node.client_transport || "xhttp"),
    transit_transport: asString(base.transit_transport, node.transit_transport || "xhttp"),
    reality_mode: asString(base.reality_mode, node.reality_mode || "self_steal"),
    reality_sni: asString(base.reality_sni, node.reality_sni || ""),
    reality_dest: asString(base.reality_dest, node.reality_dest || ""),
    cover_tls_port: asNumber(base.cover_tls_port, node.cover_tls_port || 9443),
    exit_sni_mux: asBoolean(base.exit_sni_mux, node.exit_sni_mux ?? false),
    direct_port: asNumber(base.direct_port, node.direct_port || 8443),
    transit_port: asNumber(base.transit_port, node.transit_port || 8444),
    client_fingerprint: asString(base.client_fingerprint, "firefox"),
    spider_x: asString(base.spider_x, "/"),
    xhttp_path: asString(base.xhttp_path, "/xhttp"),
    xhttp_mode: asString(base.xhttp_mode, "stream-one"),
    x_padding_bytes: asString(base.x_padding_bytes, "100-1000"),
    domain_strategy: asString(base.domain_strategy, "auto"),
    block_private_ips: normalizeSniffingToggle(base.block_private_ips),
    ...base
  };
}

export function resolveXrayFormValues(
  node: NodeDTO,
  coreConfig: Record<string, unknown>
): XrayResolvedConfig {
  const xmux = isRecord(coreConfig.xmux) ? coreConfig.xmux : {};
  const sockopt = isRecord(coreConfig.sockopt) ? coreConfig.sockopt : {};
  const sniffing = isRecord(coreConfig.sniffing) ? coreConfig.sniffing : {};
  const rawShortIds = asStringArray(coreConfig.short_ids);
  const shortIds =
    rawShortIds.length > 0
      ? rawShortIds
      : node.reality_short_id
        ? [node.reality_short_id]
        : [];

  return {
    client_transport: asString(coreConfig.client_transport, node.client_transport || "xhttp"),
    transit_transport: asString(
      coreConfig.transit_transport,
      node.transit_transport || "xhttp"
    ),
    client_fingerprint: asString(coreConfig.client_fingerprint, "firefox") || "firefox",
    spider_x: asString(coreConfig.spider_x, "/"),
    xhttp_path: asString(coreConfig.xhttp_path, "/xhttp"),
    xhttp_mode: asString(coreConfig.xhttp_mode, "stream-one"),
    x_padding_bytes: asString(coreConfig.x_padding_bytes, "100-1000"),
    ws_path: asString(coreConfig.ws_path, "/ws"),
    ws_host: asString(coreConfig.ws_host, ""),
    grpc_service_name: asString(coreConfig.grpc_service_name, "waygate"),
    httpupgrade_path: asString(coreConfig.httpupgrade_path, "/httpupgrade"),
    httpupgrade_host: asString(coreConfig.httpupgrade_host, ""),
    reality_mode: asString(coreConfig.reality_mode, node.reality_mode || "self_steal"),
    reality_sni: asString(coreConfig.reality_sni, node.reality_sni || ""),
    reality_dest: asString(coreConfig.reality_dest, node.reality_dest || ""),
    cover_tls_port: asNumber(coreConfig.cover_tls_port, node.cover_tls_port || 9443),
    short_ids: shortIds,
    exit_sni_mux: asBoolean(coreConfig.exit_sni_mux, node.exit_sni_mux ?? false),
    direct_port: asNumber(coreConfig.direct_port, node.direct_port || 8443),
    transit_port: asNumber(coreConfig.transit_port, node.transit_port || 8444),
    xmux_h_keep_alive_period: asOptionalIntString(xmux.h_keep_alive_period),
    xmux_max_concurrency: asString(xmux.max_concurrency, ""),
    xmux_max_connections: asString(xmux.max_connections, ""),
    sockopt_tcp_keep_alive_interval: asOptionalIntString(sockopt.tcp_keep_alive_interval),
    sockopt_tcp_fast_open: asBoolean(sockopt.tcp_fast_open, false),
    sockopt_accept_proxy_protocol: asBoolean(sockopt.accept_proxy_protocol, false),
    domain_strategy: asString(coreConfig.domain_strategy, "auto") || "auto",
    sniffing_enabled: normalizeSniffingToggle(sniffing.enabled),
    sniffing_dest_override: asStringArray(sniffing.dest_override),
    sniffing_route_only: asBoolean(sniffing.route_only, false),
    block_private_ips: normalizeSniffingToggle(coreConfig.block_private_ips)
  };
}

export function resolveHAProxyFormValues(
  coreConfig: Record<string, unknown>
): HAProxyResolvedConfig {
  const sniRaw = asString(coreConfig.sni_routing_mode, "auto").toLowerCase();
  const sniMode =
    sniRaw === "always" || sniRaw === "off" || sniRaw === "auto" ? sniRaw : "auto";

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
    timeout_tunnel_sec: asNumber(coreConfig.timeout_tunnel_sec, 3600)
  };
}

export function setNestedConfigField(
  config: Record<string, unknown>,
  groupKey: string,
  fieldKey: string,
  value: unknown
): Record<string, unknown> {
  const next = cloneConfigObject(config);
  const group = isRecord(next[groupKey]) ? { ...next[groupKey] } : {};
  if (value === undefined || value === "" || (Array.isArray(value) && value.length === 0)) {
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
  if (!trimmed) {
    return undefined;
  }
  const num = Number.parseInt(trimmed, 10);
  return Number.isFinite(num) ? num : undefined;
}

export function parseSniMapFromHAProxyRendered(renderedConfig?: string): Map<number, string> {
  const map = new Map<number, string>();
  if (!renderedConfig) {
    return map;
  }
  const regex = /use_backend\s+bk_chain_(\d+)\s+if\s+\{\s*req\.ssl_sni\s+-i\s+([^\s}]+)\s*\}/g;
  let match: RegExpExecArray | null = regex.exec(renderedConfig);
  while (match !== null) {
    const chainId = Number.parseInt(match[1], 10);
    if (Number.isFinite(chainId) && match[2]) {
      map.set(chainId, match[2]);
    }
    match = regex.exec(renderedConfig);
  }
  return map;
}

function buildSingleHAProxyRoute(params: {
  chain: ChainDTO;
  nodeId: number;
  defaultListenPort: number;
  sniFromRendered: Map<number, string>;
  nodeMap: Map<number, NodeDTO>;
}): ActiveHAProxyRoute | null {
  const { chain, nodeId, defaultListenPort, sniFromRendered, nodeMap } = params;
  if (!chain.enabled || chain.egress_mode === "blackhole") {
    return null;
  }
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const hopIdx = sortedHops.findIndex(
    (h) => h.kind === "node" && h.node_id !== null && h.node_id === nodeId
  );
  if (hopIdx < 0 || hopIdx + 1 >= sortedHops.length) {
    return null;
  }
  const nextHop = sortedHops[hopIdx + 1];
  const entryPort = chain.entry_port > 0 ? chain.entry_port : defaultListenPort || 443;
  const termHop = findTerminatingNodeHop(sortedHops, hopIdx + 1, nodeMap);
  const termNode = termHop?.node_id ? nodeMap.get(termHop.node_id) : undefined;
  const downstreamSni = sniFromRendered.get(chain.id) ?? (termNode?.reality_sni || null);

  const targetNodeName =
    nextHop.kind === "node"
      ? nextHop.node_name || `#${nextHop.node_id ?? "?"}`
      : nextHop.gateway_name || `#${nextHop.gateway_id ?? "?"}`;

  return {
    chainId: chain.id,
    chainName: chain.name,
    chainLabel: chain.label,
    entryPort,
    downstreamSni,
    targetNodeName,
    transitFamily: nextHop.transit_family || "auto",
    terminatingNodeName: termHop?.node_name || null
  };
}

export function computeActiveHAProxyRoutes(params: {
  nodeId: number;
  chains: ChainDTO[];
  defaultListenPort: number;
  renderedConfig?: string;
  nodes?: NodeDTO[];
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
      nodeMap
    });
    if (route) {
      routes.push(route);
    }
  }

  return routes.sort((a, b) => a.entryPort - b.entryPort || a.chainId - b.chainId);
}

function findTerminatingNodeHop(
  sortedHops: ChainDTO["hops"],
  startIdx: number,
  nodeMap: Map<number, NodeDTO>
): ChainDTO["hops"][number] | null {
  for (let i = startIdx; i < sortedHops.length; i += 1) {
    const h = sortedHops[i];
    if (h.kind !== "node" || !h.node_id) {
      continue;
    }
    const matched = nodeMap.get(h.node_id);
    if (!matched || matched.core_type !== "haproxy") {
      return h;
    }
  }
  return null;
}

export function buildNodeConfigPayload(params: {
  coreType: string;
  configMode: NodeConfigMode;
  coreConfig: Record<string, unknown>;
  configTemplate: string;
  apply?: boolean;
}): NodeConfigUpdateInput {
  const payload: NodeConfigUpdateInput = {
    core_type: params.coreType,
    config_mode: params.configMode,
    core_config: params.coreConfig
  };
  if (params.configMode !== "managed") {
    payload.config_template = params.configTemplate;
  }
  if (params.apply !== undefined) {
    payload.apply = params.apply;
  }
  return payload;
}

export function hasRedactedSecrets(text: string): boolean {
  return text.includes("[REDACTED]") || text.includes("***REDACTED***");
}

function splitConfigLines(raw: string): string[] {
  if (!raw) {
    return [];
  }
  const normalized = raw.replace(/\r\n/g, "\n");
  const lines = normalized.split("\n");
  if (lines.length > 1 && lines[lines.length - 1] === "") {
    lines.pop();
  }
  return lines;
}

function computeSimpleFallbackDiff(oldLines: string[], newLines: string[]): DiffLine[] {
  const lines: DiffLine[] = [];
  oldLines.forEach((text, i) => {
    lines.push({ kind: "remove", oldLine: i + 1, newLine: null, text });
  });
  newLines.forEach((text, i) => {
    lines.push({ kind: "add", oldLine: null, newLine: i + 1, text });
  });
  return lines;
}

function backtrackLcsDiff(
  oldLines: string[],
  newLines: string[],
  dp: Int32Array,
  cols: number
): DiffLine[] {
  const reversed: DiffLine[] = [];
  let i = oldLines.length;
  let j = newLines.length;
  while (i > 0 || j > 0) {
    if (i > 0 && j > 0 && oldLines[i - 1] === newLines[j - 1]) {
      reversed.push({ kind: "context", oldLine: i, newLine: j, text: oldLines[i - 1] });
      i -= 1;
      j -= 1;
    } else if (j > 0 && (i === 0 || dp[i * cols + (j - 1)] >= dp[(i - 1) * cols + j])) {
      reversed.push({ kind: "add", oldLine: null, newLine: j, text: newLines[j - 1] });
      j -= 1;
    } else {
      reversed.push({ kind: "remove", oldLine: i, newLine: null, text: oldLines[i - 1] });
      i -= 1;
    }
  }
  return reversed.reverse();
}

export function computeLineDiff(oldText: string, newText: string): DiffResult {
  const oldLines = splitConfigLines(oldText);
  const newLines = splitConfigLines(newText);

  if (oldLines.length === 0 && newLines.length === 0) {
    return { lines: [], addedCount: 0, removedCount: 0, unchangedCount: 0, identical: true };
  }

  let lines: DiffLine[];
  if (oldLines.length * newLines.length > 1_200_000) {
    lines = computeSimpleFallbackDiff(oldLines, newLines);
  } else {
    const m = oldLines.length;
    const n = newLines.length;
    const cols = n + 1;
    const dp = new Int32Array((m + 1) * cols);
    for (let i = 1; i <= m; i += 1) {
      for (let j = 1; j <= n; j += 1) {
        dp[i * cols + j] =
          oldLines[i - 1] === newLines[j - 1]
            ? dp[(i - 1) * cols + (j - 1)] + 1
            : Math.max(dp[(i - 1) * cols + j], dp[i * cols + (j - 1)]);
      }
    }
    lines = backtrackLcsDiff(oldLines, newLines, dp, cols);
  }

  let addedCount = 0;
  let removedCount = 0;
  let unchangedCount = 0;
  for (const line of lines) {
    if (line.kind === "add") {
      addedCount += 1;
    } else if (line.kind === "remove") {
      removedCount += 1;
    } else {
      unchangedCount += 1;
    }
  }

  return {
    lines,
    addedCount,
    removedCount,
    unchangedCount,
    identical: addedCount === 0 && removedCount === 0
  };
}

export function buildSplitDiffRows(lines: DiffLine[]): DiffSplitRow[] {
  const rows: DiffSplitRow[] = [];
  let idx = 0;
  while (idx < lines.length) {
    const cur = lines[idx];
    if (cur.kind === "context") {
      rows.push({ left: cur, right: cur });
      idx += 1;
      continue;
    }
    const removes: DiffLine[] = [];
    const adds: DiffLine[] = [];
    while (idx < lines.length && lines[idx].kind === "remove") {
      removes.push(lines[idx]);
      idx += 1;
    }
    while (idx < lines.length && lines[idx].kind === "add") {
      adds.push(lines[idx]);
      idx += 1;
    }
    const maxLen = Math.max(removes.length, adds.length);
    for (let k = 0; k < maxLen; k += 1) {
      rows.push({ left: removes[k] ?? null, right: adds[k] ?? null });
    }
  }
  return rows;
}

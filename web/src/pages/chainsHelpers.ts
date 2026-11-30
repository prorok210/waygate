import type {
  ChainCreateInput,
  ChainDTO,
  ChainEgressMode,
  ChainHopDTO,
  ChainHopInput,
  ChainHopKind,
  ChainHopProbeResultDTO,
  ChainHopTransitFamily,
  ChainPatchInput,
  ChainProbeResultDTO,
  CoreSpecDTO,
  GatewayDTO,
  NodeDTO
} from "../api/types";
import type { I18nKey, Lang, TranslateFn } from "../i18n";
import { translateChainsL4 } from "./chainsL4I18n";

export const MAX_CHAIN_HOPS = 16;
export const CHAIN_HIGH_LATENCY_MS = 120;

export type ChainBuilderRoute =
  { mode: "list" } | { mode: "create" } | { mode: "edit"; chainId: number };

export type ChainStatusFilter = "all" | "enabled" | "disabled" | "issues";
export type CatalogQuickFilter = "all" | "online" | "wg0";

export function parseChainsSubHash(rawHash: string): ChainBuilderRoute {
  const cleaned = rawHash.replace(/^#\/?/, "").trim();
  if (!cleaned) {
    return { mode: "list" };
  }
  const parts = cleaned.split("/");
  if (parts[0] !== "chains") {
    return { mode: "list" };
  }
  if (parts[1] === "new") {
    return { mode: "create" };
  }
  if (parts[1] && /^\d+$/.test(parts[1]) && (parts[2] === "edit" || parts[2] === undefined)) {
    const chainId = Number(parts[1]);
    if (Number.isSafeInteger(chainId) && chainId > 0) {
      return { mode: "edit", chainId };
    }
  }
  return { mode: "list" };
}

export function formatChainsSubHash(route: ChainBuilderRoute): string {
  if (route.mode === "create") {
    return "#chains/new";
  }
  if (route.mode === "edit") {
    return `#chains/${route.chainId}/edit`;
  }
  return "#chains";
}

export function writeChainsSubHash(route: ChainBuilderRoute): void {
  if (typeof window === "undefined" || typeof window.history?.replaceState !== "function") {
    return;
  }
  const current = (window.location?.hash ?? "").trim();
  if (current && !current.startsWith("#chains") && !current.startsWith("#/chains")) {
    return;
  }
  const nextHash = formatChainsSubHash(route);
  if (current === nextHash) {
    return;
  }
  try {
    window.history.replaceState(null, "", nextHash);
  } catch {
    // Ignore SecurityError under restricted History API environments.
  }
}

export interface ChainsKpiSummary {
  totalChains: number;
  enabledChains: number;
  disabledChains: number;
  probedChains: number;
  probedLinksOk: number;
  probedLinksDegraded: number;
  probedLinksFailed: number;
  probedLinksTotal: number;
  avgProbeRttMs: number | null;
  boundSubscriptionsCount: number | null;
  avgHops: number;
}

export function computeChainsKpiSummary(
  chains: ChainDTO[],
  probeResults: Record<number, ChainProbeResultDTO>,
  boundSubscriptionsCount: number | null = null
): ChainsKpiSummary {
  let enabledChains = 0;
  let totalHops = 0;
  for (const chain of chains) {
    if (chain.enabled) {
      enabledChains += 1;
    }
    totalHops += chain.hops.length;
  }

  let probedChains = 0;
  let probedLinksOk = 0;
  let probedLinksDegraded = 0;
  let probedLinksFailed = 0;
  let rttSum = 0;
  let rttCount = 0;

  for (const chain of chains) {
    const res = probeResults[chain.id];
    if (!res) {
      continue;
    }
    probedChains += 1;
    for (const hop of res.hops) {
      if (hop.skipped) {
        continue;
      }
      if (!hop.ok) {
        probedLinksFailed += 1;
      } else if (hop.rtt_ms >= CHAIN_HIGH_LATENCY_MS) {
        probedLinksDegraded += 1;
        rttSum += hop.rtt_ms;
        rttCount += 1;
      } else {
        probedLinksOk += 1;
        if (hop.rtt_ms > 0) {
          rttSum += hop.rtt_ms;
          rttCount += 1;
        }
      }
    }
    if (res.gateway_probe) {
      if (!res.gateway_probe.ok) {
        probedLinksFailed += 1;
      } else if (res.gateway_probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS) {
        probedLinksDegraded += 1;
        rttSum += res.gateway_probe.rtt_ms;
        rttCount += 1;
      } else {
        probedLinksOk += 1;
        if (res.gateway_probe.rtt_ms > 0) {
          rttSum += res.gateway_probe.rtt_ms;
          rttCount += 1;
        }
      }
    }
  }

  const probedLinksTotal = probedLinksOk + probedLinksDegraded + probedLinksFailed;
  return {
    totalChains: chains.length,
    enabledChains,
    disabledChains: chains.length - enabledChains,
    probedChains,
    probedLinksOk,
    probedLinksDegraded,
    probedLinksFailed,
    probedLinksTotal,
    avgProbeRttMs: rttCount > 0 ? Math.round(rttSum / rttCount) : null,
    boundSubscriptionsCount,
    avgHops: chains.length > 0 ? Math.round((totalHops / chains.length) * 10) / 10 : 0
  };
}

export function chainHasProbeIssue(probe?: ChainProbeResultDTO): boolean {
  if (!probe) {
    return false;
  }
  if (!probe.ok) {
    return true;
  }
  if (probe.hops.some((h) => !h.skipped && h.ok && h.rtt_ms >= CHAIN_HIGH_LATENCY_MS)) {
    return true;
  }
  return Boolean(
    probe.gateway_probe &&
    probe.gateway_probe.ok &&
    probe.gateway_probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS
  );
}

export function countChainsByStatus(
  chains: ChainDTO[],
  probeResults: Record<number, ChainProbeResultDTO>
): Record<ChainStatusFilter, number> {
  const counts: Record<ChainStatusFilter, number> = {
    all: chains.length,
    enabled: 0,
    disabled: 0,
    issues: 0
  };
  for (const chain of chains) {
    if (chain.enabled) {
      counts.enabled += 1;
    } else {
      counts.disabled += 1;
    }
    if (chainHasProbeIssue(probeResults[chain.id])) {
      counts.issues += 1;
    }
  }
  return counts;
}

export function filterChainsList(
  chains: ChainDTO[],
  gateways: GatewayDTO[],
  probeResults: Record<number, ChainProbeResultDTO>,
  query: string,
  status: ChainStatusFilter
): ChainDTO[] {
  const gwById = new Map(gateways.map((g) => [g.id, g.name.toLowerCase()]));
  const needle = query.trim().toLowerCase();

  return chains.filter((chain) => {
    if (status === "enabled" && !chain.enabled) {
      return false;
    }
    if (status === "disabled" && chain.enabled) {
      return false;
    }
    if (status === "issues" && !chainHasProbeIssue(probeResults[chain.id])) {
      return false;
    }
    if (!needle) {
      return true;
    }
    const egressGw = chain.gateway_id ? (gwById.get(chain.gateway_id) ?? "") : "";
    const hopNames = chain.hops
      .map((h) => `${h.node_name} ${h.gateway_name} ${h.transit_family}`)
      .join(" ");
    const haystack = [chain.name, chain.label, chain.egress_mode, egressGw, hopNames]
      .join(" ")
      .toLowerCase();
    return haystack.includes(needle);
  });
}

export function filterCatalogNodes(
  nodes: NodeDTO[],
  query: string,
  quickFilter: CatalogQuickFilter
): NodeDTO[] {
  const needle = query.trim().toLowerCase();
  return nodes.filter((node) => {
    if (quickFilter === "online" && (!node.enabled || Boolean(node.last_error.trim()))) {
      return false;
    }
    if (quickFilter === "wg0" && !node.wg_ip.trim()) {
      return false;
    }
    if (!needle) {
      return true;
    }
    const haystack = [
      node.name,
      node.core_type ?? "xray",
      node.public_ipv4,
      node.public_ipv6,
      node.wg_ip,
      node.public_domain,
      node.client_transport,
      node.host_label_base
    ]
      .join(" ")
      .toLowerCase();
    return haystack.includes(needle);
  });
}

export function filterCatalogGateways(
  gateways: GatewayDTO[],
  query: string,
  quickFilter: CatalogQuickFilter
): GatewayDTO[] {
  const needle = query.trim().toLowerCase();
  return gateways.filter((gw) => {
    if (quickFilter === "online" && gw.last_probe_ok !== true) {
      return false;
    }
    if (quickFilter === "wg0" && gw.protocol !== "wireguard") {
      return false;
    }
    if (!needle) {
      return true;
    }
    const host = typeof gw.summary?.host === "string" ? gw.summary.host : "";
    const haystack = [gw.name, gw.protocol, host, gw.last_probe_egress_ip]
      .join(" ")
      .toLowerCase();
    return haystack.includes(needle);
  });
}

export interface ChainHopFormItem {
  uid?: string;
  kind: ChainHopKind;
  node_id: string;
  gateway_id: string;
  transit_family: ChainHopTransitFamily;
  transit_uuid: string;
}

export interface ChainFormState {
  id: number | null;
  name: string;
  label: string;
  entry_port: string;
  egress_mode: ChainEgressMode;
  gateway_id: string;
  enabled: boolean;
  hops: ChainHopFormItem[];
}

export interface PuzzleMutationResult {
  ok: boolean;
  form: ChainFormState;
  errorKey?: I18nKey;
  errorMessage?: string;
  noticeKey?: I18nKey;
  noticeMessage?: string;
}

export type ChainL4ErrorCode =
  | "no_terminating_xray"
  | "finish_on_haproxy"
  | "haproxy_after_terminating"
  | "gateway_after_haproxy";

export interface ChainL4ValidationError {
  code: ChainL4ErrorCode;
  hopIndex: number;
  message: string;
  tileMessage: string;
}

export interface ChainL4Analysis {
  hasHAProxyHop: boolean;
  terminatingHopIndex: number;
  terminatingNode: NodeDTO | null;
  l4HopIndices: number[];
  l4Edges: number[];
  error: ChainL4ValidationError | null;
  hopErrors: Record<number, ChainL4ValidationError>;
}

export function resolveNodeCoreType(node?: Pick<NodeDTO, "core_type"> | null): string {
  const raw = node?.core_type?.trim().toLowerCase();
  return raw || "xray";
}

export function resolveCoreCapabilities(
  coreType: string,
  cores?: CoreSpecDTO[]
): { supportsClientTermination: boolean; supportsL4Passthrough: boolean } {
  const normalized = coreType.trim().toLowerCase() || "xray";
  const spec = cores?.find((c) => c.type.trim().toLowerCase() === normalized);
  if (spec) {
    return {
      supportsClientTermination: spec.capabilities.supports_client_termination,
      supportsL4Passthrough: spec.capabilities.supports_l4_passthrough
    };
  }
  if (normalized === "haproxy") {
    return {
      supportsClientTermination: false,
      supportsL4Passthrough: true
    };
  }
  return {
    supportsClientTermination: true,
    supportsL4Passthrough: false
  };
}

export function formatCoreTypeBadgeLabel(
  coreType: string,
  lang: Lang,
  cores?: CoreSpecDTO[]
): string {
  const normalized = coreType.trim().toLowerCase() || "xray";
  if (normalized === "haproxy") {
    return translateChainsL4(lang, "coreHaproxyBadge");
  }
  if (normalized === "xray") {
    return translateChainsL4(lang, "coreXrayBadge");
  }
  const spec = cores?.find((c) => c.type.trim().toLowerCase() === normalized);
  if (spec?.display_name?.trim()) {
    return spec.display_name.trim();
  }
  return translateChainsL4(lang, "coreUnknownBadge", { core: coreType.trim() || "xray" });
}

export function getCoreBadgeToneClass(coreType: string): string {
  const normalized = coreType.trim().toLowerCase() || "xray";
  if (normalized === "haproxy") {
    return "is-warn";
  }
  if (normalized === "xray") {
    return "is-info";
  }
  return "is-accent";
}

export function isL4PassthroughNode(
  node: Pick<NodeDTO, "core_type"> | undefined,
  cores?: CoreSpecDTO[]
): boolean {
  if (!node) {
    return false;
  }
  return resolveCoreCapabilities(resolveNodeCoreType(node), cores).supportsL4Passthrough;
}

function resolveHopNode(
  hop: ChainHopFormItem | undefined,
  nodes?: NodeDTO[]
): NodeDTO | undefined {
  if (!hop || hop.kind !== "node" || !hop.node_id.trim() || !nodes || nodes.length === 0) {
    return undefined;
  }
  return nodes.find((n) => String(n.id) === hop.node_id.trim());
}

function isHopL4Passthrough(
  hop: ChainHopFormItem | undefined,
  nodes?: NodeDTO[],
  cores?: CoreSpecDTO[]
): boolean {
  return isL4PassthroughNode(resolveHopNode(hop, nodes), cores);
}

export function isHAProxySourceHop(
  hops: ChainHopFormItem[],
  idx: number,
  nodes: NodeDTO[],
  cores?: CoreSpecDTO[]
): boolean {
  if (idx <= 0 || hops[idx]?.kind !== "node") {
    return false;
  }
  return isHopL4Passthrough(hops[idx - 1], nodes, cores);
}

interface L4TopologyScan {
  l4HopIndices: number[];
  l4Edges: number[];
  terminatingHopIndex: number;
  terminatingNode: NodeDTO | null;
  allNodeHopsResolved: boolean;
}

function scanL4Topology(
  hops: ChainHopFormItem[],
  nodeById: Map<string, NodeDTO>,
  cores?: CoreSpecDTO[]
): L4TopologyScan {
  const l4HopIndices: number[] = [];
  const l4Edges: number[] = [];
  let terminatingHopIndex = -1;
  let terminatingNode: NodeDTO | null = null;
  let totalNodeHops = 0;
  let resolvedNodeHops = 0;

  for (let i = 0; i < hops.length; i += 1) {
    const hop = hops[i];
    if (hop.kind !== "node") {
      continue;
    }
    totalNodeHops += 1;
    const node = hop.node_id.trim() ? nodeById.get(hop.node_id.trim()) : undefined;
    if (!node) {
      continue;
    }
    resolvedNodeHops += 1;
    const caps = resolveCoreCapabilities(resolveNodeCoreType(node), cores);
    if (caps.supportsL4Passthrough) {
      l4HopIndices.push(i);
    } else if (caps.supportsClientTermination && terminatingHopIndex === -1) {
      terminatingHopIndex = i;
      terminatingNode = node;
    }
  }

  for (let i = 1; i < hops.length; i += 1) {
    if (hops[i]?.kind === "node" && l4HopIndices.includes(i - 1)) {
      l4Edges.push(i);
    }
  }

  return {
    l4HopIndices,
    l4Edges,
    terminatingHopIndex,
    terminatingNode,
    allNodeHopsResolved: totalNodeHops > 0 && resolvedNodeHops === totalNodeHops
  };
}

function evaluateL4HopErrors(
  hops: ChainHopFormItem[],
  nodeById: Map<string, NodeDTO>,
  scan: L4TopologyScan,
  lang: Lang
): {
  hopErrors: Record<number, ChainL4ValidationError>;
  gatewayAfterError: ChainL4ValidationError | null;
  finishOnHaproxyError: ChainL4ValidationError | null;
  afterTerminatingError: ChainL4ValidationError | null;
} {
  const hopErrors: Record<number, ChainL4ValidationError> = {};
  let gatewayAfterError: ChainL4ValidationError | null = null;
  let finishOnHaproxyError: ChainL4ValidationError | null = null;
  let afterTerminatingError: ChainL4ValidationError | null = null;

  for (const idx of scan.l4HopIndices) {
    const nodeName = nodeById.get(hops[idx].node_id.trim())?.name ?? `#${idx + 1}`;
    if (hops[idx + 1]?.kind === "gateway") {
      const err: ChainL4ValidationError = {
        code: "gateway_after_haproxy",
        hopIndex: idx + 1,
        message: translateChainsL4(lang, "errGatewayDirectlyAfterHaproxy", {
          node: nodeName,
          gwIndex: idx + 2
        }),
        tileMessage: translateChainsL4(lang, "hopTileInvalidBeforeGateway")
      };
      hopErrors[idx + 1] = err;
      gatewayAfterError ??= err;
    }
    if (idx === hops.length - 1) {
      const err: ChainL4ValidationError = {
        code: "finish_on_haproxy",
        hopIndex: idx,
        message: translateChainsL4(lang, "errFinishOnHaproxy", { node: nodeName }),
        tileMessage: translateChainsL4(lang, "hopTileInvalidFinishHaproxy")
      };
      hopErrors[idx] = err;
      finishOnHaproxyError ??= err;
    } else if (scan.terminatingHopIndex !== -1 && idx > scan.terminatingHopIndex) {
      const exitName = scan.terminatingNode?.name ?? `#${scan.terminatingHopIndex + 1}`;
      const err: ChainL4ValidationError = {
        code: "haproxy_after_terminating",
        hopIndex: idx,
        message: translateChainsL4(lang, "errHaproxyAfterTerminating", {
          node: nodeName,
          exit: exitName
        }),
        tileMessage: translateChainsL4(lang, "hopTileInvalidAfterTerminating")
      };
      hopErrors[idx] = err;
      afterTerminatingError ??= err;
    }
  }

  return { hopErrors, gatewayAfterError, finishOnHaproxyError, afterTerminatingError };
}

export function analyzeChainL4Topology(
  hops: ChainHopFormItem[],
  nodes: NodeDTO[],
  cores?: CoreSpecDTO[],
  lang: Lang = "en"
): ChainL4Analysis {
  const nodeById = new Map(nodes.map((n) => [String(n.id), n]));
  const scan = scanL4Topology(hops, nodeById, cores);
  const hasHAProxyHop = scan.l4HopIndices.length > 0;
  const evalRes = evaluateL4HopErrors(hops, nodeById, scan, lang);

  let error: ChainL4ValidationError | null = null;
  const gatewayBeforeTerm =
    evalRes.gatewayAfterError &&
    (scan.terminatingHopIndex === -1 ||
      evalRes.gatewayAfterError.hopIndex - 1 < scan.terminatingHopIndex);

  if (gatewayBeforeTerm) {
    error = evalRes.gatewayAfterError;
  } else if (scan.terminatingHopIndex === -1 && (hasHAProxyHop || scan.allNodeHopsResolved)) {
    error = {
      code: "no_terminating_xray",
      hopIndex: scan.l4HopIndices[scan.l4HopIndices.length - 1] ?? 0,
      message: translateChainsL4(lang, "errNoTerminatingXray"),
      tileMessage: translateChainsL4(lang, "hopTileInvalidFinishHaproxy")
    };
  } else {
    error =
      evalRes.finishOnHaproxyError ??
      evalRes.afterTerminatingError ??
      evalRes.gatewayAfterError;
  }

  return {
    hasHAProxyHop,
    terminatingHopIndex: scan.terminatingHopIndex,
    terminatingNode: scan.terminatingNode,
    l4HopIndices: scan.l4HopIndices,
    l4Edges: scan.l4Edges,
    error,
    hopErrors: evalRes.hopErrors
  };
}

let hopUidSeq = 1;

function nextHopUid(): string {
  const id = `hop-${hopUidSeq}`;
  hopUidSeq += 1;
  return id;
}

export function createNodeHopItem(
  nodeId = "",
  transitFamily: ChainHopTransitFamily = "ipv4"
): ChainHopFormItem {
  return {
    uid: nextHopUid(),
    kind: "node",
    node_id: nodeId,
    gateway_id: "",
    transit_family: transitFamily === "auto" ? "ipv4" : transitFamily,
    transit_uuid: ""
  };
}

export function createGatewayHopItem(gatewayId = ""): ChainHopFormItem {
  return {
    uid: nextHopUid(),
    kind: "gateway",
    node_id: "",
    gateway_id: gatewayId,
    transit_family: "auto",
    transit_uuid: ""
  };
}

export function emptyChainForm(): ChainFormState {
  return {
    id: null,
    name: "",
    label: "",
    entry_port: "0",
    egress_mode: "direct",
    gateway_id: "",
    enabled: true,
    hops: [createNodeHopItem()]
  };
}

export function chainToFormState(chain: ChainDTO): ChainFormState {
  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  return {
    id: chain.id,
    name: chain.name,
    label: chain.label,
    entry_port: String(chain.entry_port),
    egress_mode: chain.egress_mode,
    gateway_id: chain.gateway_id != null ? String(chain.gateway_id) : "",
    enabled: chain.enabled,
    hops:
      sortedHops.length > 0
        ? sortedHops.map((h) => ({
            uid: nextHopUid(),
            kind: h.kind === "gateway" ? "gateway" : "node",
            node_id: h.node_id != null ? String(h.node_id) : "",
            gateway_id: h.gateway_id != null ? String(h.gateway_id) : "",
            transit_family: h.kind === "gateway" ? "auto" : h.transit_family,
            transit_uuid: h.transit_uuid
          }))
        : [createNodeHopItem()]
  };
}

export function formatChainHopLabel(
  hop: Pick<ChainHopDTO, "kind" | "node_id" | "node_name" | "gateway_id" | "gateway_name">
): string {
  if (hop.kind === "gateway") {
    if (hop.gateway_name) {
      return hop.gateway_name;
    }
    return hop.gateway_id != null ? `#${hop.gateway_id}` : "—";
  }
  if (hop.node_name) {
    return hop.node_name;
  }
  return hop.node_id != null ? `#${hop.node_id}` : "—";
}

export function formatProbeEndpointLabel(
  hop: ChainHopProbeResultDTO,
  side: "from" | "to"
): string {
  const kind = side === "from" ? hop.from_kind : hop.to_kind;
  if (kind === "gateway") {
    const name = side === "from" ? hop.from_gateway_name : hop.to_gateway_name;
    const id = side === "from" ? hop.from_gateway_id : hop.to_gateway_id;
    return name || (id != null ? `#${id}` : "—");
  }
  const name = side === "from" ? hop.from_node_name : hop.to_node_name;
  const id = side === "from" ? hop.from_node_id : hop.to_node_id;
  return name || (id != null ? `#${id}` : "—");
}

export function isWg0ForbiddenAt(hops: ChainHopFormItem[], idx: number): boolean {
  return idx > 0 && hops[idx - 1]?.kind === "gateway";
}

export function missingTransitIpField(
  node: NodeDTO | undefined,
  family: ChainHopTransitFamily
): string | null {
  if (!node || family === "auto") {
    return null;
  }
  switch (family) {
    case "ipv4":
      return node.public_ipv4.trim() ? null : "public_ipv4";
    case "ipv6":
      return node.public_ipv6.trim() ? null : "public_ipv6";
    case "wg0":
      return node.wg_ip.trim() ? null : "wg_ip";
  }
}

export function missingSenderIpv6NodeName(
  hops: ChainHopFormItem[],
  idx: number,
  nodes: NodeDTO[]
): string | null {
  const hop = hops[idx];
  if (idx <= 0 || !hop || hop.kind !== "node" || hop.transit_family !== "ipv6") {
    return null;
  }
  const prevHop = hops[idx - 1];
  if (!prevHop || prevHop.kind !== "node" || !prevHop.node_id.trim()) {
    return null;
  }
  const prevNode = nodes.find((n) => String(n.id) === prevHop.node_id);
  if (!prevNode || prevNode.public_ipv6.trim()) {
    return null;
  }
  return prevNode.name;
}

export function getHopPillProbeClass(
  hopIndex: number,
  probing: boolean,
  probeResult?: ChainProbeResultDTO,
  hopProbe?: ChainHopProbeResultDTO
): string {
  if (probing) {
    return "is-probing";
  }
  if (!probeResult) {
    return "";
  }
  if (hopIndex === 0) {
    return probeResult.ok ? "is-ok" : "";
  }
  if (!hopProbe) {
    return "";
  }
  if (hopProbe.skipped) {
    return "is-skipped";
  }
  if (!hopProbe.ok) {
    return "is-fail";
  }
  return hopProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? "is-degraded" : "is-ok";
}

export function getUsedNodeIds(hops: ChainHopFormItem[]): Set<string> {
  const used = new Set<string>();
  for (const hop of hops) {
    if (hop.kind === "node" && hop.node_id.trim()) {
      used.add(hop.node_id.trim());
    }
  }
  return used;
}

export function getUsedGatewayIds(
  hops: ChainHopFormItem[],
  egressMode: ChainEgressMode,
  egressGatewayId: string
): { hopIds: Set<string>; egressId: string | null } {
  const hopIds = new Set<string>();
  for (const hop of hops) {
    if (hop.kind === "gateway" && hop.gateway_id.trim()) {
      hopIds.add(hop.gateway_id.trim());
    }
  }
  const egressId =
    egressMode === "gateway" && egressGatewayId.trim() ? egressGatewayId.trim() : null;
  return { hopIds, egressId };
}

function normalizeHops(hops: ChainHopFormItem[]): {
  hops: ChainHopFormItem[];
  normalizedWg0: boolean;
} {
  let normalizedWg0 = false;
  const next = hops.map((hop, idx) => {
    if (hop.kind === "gateway") {
      return {
        ...hop,
        node_id: "",
        transit_family: "auto" as const,
        transit_uuid: ""
      };
    }
    const prevIsGateway = idx > 0 && hops[idx - 1]?.kind === "gateway";
    let nextFamily = hop.transit_family === "auto" ? "ipv4" : hop.transit_family;
    if (idx === 0) {
      nextFamily = "ipv4";
    } else if (prevIsGateway && nextFamily === "wg0") {
      nextFamily = "ipv4";
      normalizedWg0 = true;
    }
    return {
      ...hop,
      gateway_id: "",
      transit_family: nextFamily
    };
  });
  return { hops: next, normalizedWg0 };
}

function canInsertPaletteBlock(
  form: ChainFormState,
  kind: ChainHopKind,
  id: string,
  insertIndex?: number
): I18nKey | null {
  const trimmedId = id.trim();
  if (kind === "node") {
    if (getUsedNodeIds(form.hops).has(trimmedId)) {
      return "chains.errDuplicateHopNode";
    }
    return null;
  }
  const hasEmptyEntry =
    form.hops.length === 0 ||
    (form.hops.length === 1 && form.hops[0]?.kind === "node" && !form.hops[0].node_id.trim());
  if (insertIndex === 0 || hasEmptyEntry) {
    return "chains.errHop0Gateway";
  }
  const usedGw = getUsedGatewayIds(form.hops, form.egress_mode, form.gateway_id);
  if (usedGw.hopIds.has(trimmedId)) {
    return "chains.errDuplicateGateway";
  }
  if (usedGw.egressId === trimmedId) {
    return "chains.errGatewayConflictsEgress";
  }
  return null;
}

function shouldFillEntrySlot(
  form: ChainFormState,
  kind: ChainHopKind,
  insertIndex?: number
): boolean {
  return (
    kind === "node" &&
    (insertIndex === undefined || insertIndex === 0) &&
    form.hops.length === 1 &&
    form.hops[0]?.kind === "node" &&
    !form.hops[0].node_id.trim()
  );
}

function buildPaletteInsertNotice(
  normalizedWg0: boolean,
  recommendedIpv6Applied: boolean,
  lang: Lang
): { noticeKey?: I18nKey; noticeMessage?: string } {
  if (normalizedWg0) {
    return { noticeKey: "chains.wg0AutoNormalizedNotice" };
  }
  if (recommendedIpv6Applied) {
    return { noticeMessage: translateChainsL4(lang, "recommendedIpv6AutoNotice") };
  }
  return {};
}

export function tryAddPaletteBlock(
  form: ChainFormState,
  kind: ChainHopKind,
  id: string,
  insertIndex?: number,
  nodes?: NodeDTO[],
  lang: Lang = "en",
  cores?: CoreSpecDTO[]
): PuzzleMutationResult {
  const trimmedId = id.trim();
  const guardError = canInsertPaletteBlock(form, kind, trimmedId, insertIndex);
  if (guardError) {
    return { ok: false, form, errorKey: guardError };
  }

  if (shouldFillEntrySlot(form, kind, insertIndex)) {
    const filled = form.hops.map((h, i) => (i === 0 ? { ...h, node_id: trimmedId } : h));
    return { ok: true, form: { ...form, hops: normalizeHops(filled).hops } };
  }

  if (form.hops.length >= MAX_CHAIN_HOPS) {
    return { ok: false, form, errorKey: "chains.errHopCount" };
  }

  const targetIdx =
    insertIndex === undefined
      ? form.hops.length
      : Math.max(0, Math.min(form.hops.length, insertIndex));

  const prevHop = targetIdx > 0 ? form.hops[targetIdx - 1] : undefined;
  if (kind === "gateway" && isHopL4Passthrough(prevHop, nodes, cores)) {
    const prevNode = resolveHopNode(prevHop, nodes);
    return {
      ok: false,
      form,
      errorMessage: translateChainsL4(lang, "errGatewayDirectlyAfterHaproxy", {
        node: prevNode?.name ?? `#${targetIdx}`,
        gwIndex: targetIdx + 1
      })
    };
  }

  const prevIsL4 = kind === "node" && isHopL4Passthrough(prevHop, nodes, cores);
  const newHop =
    kind === "gateway"
      ? createGatewayHopItem(trimmedId)
      : createNodeHopItem(trimmedId, prevIsL4 ? "ipv6" : "ipv4");

  const next = [...form.hops];
  next.splice(targetIdx, 0, newHop);

  const promotedEntryAfterL4 =
    kind === "node" &&
    targetIdx === 0 &&
    isHopL4Passthrough(newHop, nodes, cores) &&
    next[1]?.kind === "node" &&
    next[1].transit_family === "ipv4";
  if (promotedEntryAfterL4) {
    next[1] = { ...next[1], transit_family: "ipv6" };
  }

  const norm = normalizeHops(next);
  return {
    ok: true,
    form: { ...form, hops: norm.hops },
    ...buildPaletteInsertNotice(norm.normalizedWg0, promotedEntryAfterL4, lang)
  };
}

export function tryAddEmptyNodeHop(
  form: ChainFormState,
  nodes?: NodeDTO[],
  cores?: CoreSpecDTO[]
): PuzzleMutationResult {
  if (form.hops.length >= MAX_CHAIN_HOPS) {
    return { ok: false, form, errorKey: "chains.errHopCount" };
  }
  const prevIsL4 =
    form.hops.length > 0 && isHopL4Passthrough(form.hops[form.hops.length - 1], nodes, cores);
  const norm = normalizeHops([
    ...form.hops,
    createNodeHopItem("", prevIsL4 ? "ipv6" : "ipv4")
  ]);
  return { ok: true, form: { ...form, hops: norm.hops } };
}

export type PuzzleDragPayload =
  { source: "palette"; kind: ChainHopKind; id: string } | { source: "track"; index: number };

function isTrackDropInvalid(
  fromIndex: number,
  targetIdx: number,
  hops: ChainHopFormItem[],
  nodes?: NodeDTO[],
  cores?: CoreSpecDTO[]
): boolean {
  if (fromIndex === targetIdx) {
    return false;
  }
  if (fromIndex === 0 && targetIdx > 0 && hops[1]?.kind === "gateway") {
    return true;
  }
  const movedHop = hops[fromIndex];
  if (movedHop?.kind !== "gateway") {
    return false;
  }
  if (targetIdx === 0) {
    return true;
  }
  if (!nodes) {
    return false;
  }
  const simulated = [...hops];
  const [moved] = simulated.splice(fromIndex, 1);
  if (moved) {
    simulated.splice(targetIdx, 0, moved);
    return isHopL4Passthrough(simulated[targetIdx - 1], nodes, cores);
  }
  return false;
}

export function isDropInvalidForIndex(
  drag: PuzzleDragPayload | null,
  targetIdx: number,
  hops: ChainHopFormItem[],
  nodes?: NodeDTO[],
  cores?: CoreSpecDTO[]
): boolean {
  if (!drag) {
    return false;
  }
  if (drag.source === "track") {
    return isTrackDropInvalid(drag.index, targetIdx, hops, nodes, cores);
  }
  if (targetIdx === 0) {
    return drag.kind === "gateway";
  }
  return drag.kind === "gateway" && isHopL4Passthrough(hops[targetIdx - 1], nodes, cores);
}

function applyMovedHopL4Ipv6Default(
  next: ChainHopFormItem[],
  moved: ChainHopFormItem,
  fromIdx: number,
  toIdx: number,
  nodes?: NodeDTO[],
  cores?: CoreSpecDTO[]
): boolean {
  if (!nodes) {
    return false;
  }
  if (
    moved.kind === "node" &&
    fromIdx === 0 &&
    toIdx > 0 &&
    isHopL4Passthrough(next[toIdx - 1], nodes, cores)
  ) {
    next[toIdx] = { ...next[toIdx], transit_family: "ipv6" };
    return true;
  }
  if (
    fromIdx === 1 &&
    toIdx === 0 &&
    isHopL4Passthrough(moved, nodes, cores) &&
    next[1]?.kind === "node" &&
    next[1].transit_family === "ipv4"
  ) {
    next[1] = { ...next[1], transit_family: "ipv6" };
    return true;
  }
  return false;
}

export function tryMoveHop(
  form: ChainFormState,
  fromIdx: number,
  toIdx: number,
  nodes?: NodeDTO[],
  lang: Lang = "en",
  cores?: CoreSpecDTO[]
): PuzzleMutationResult {
  if (
    fromIdx < 0 ||
    fromIdx >= form.hops.length ||
    toIdx < 0 ||
    toIdx >= form.hops.length ||
    fromIdx === toIdx
  ) {
    return { ok: true, form };
  }
  const next = [...form.hops];
  const [moved] = next.splice(fromIdx, 1);
  if (!moved) {
    return { ok: true, form };
  }
  next.splice(toIdx, 0, moved);
  if (next[0]?.kind !== "node") {
    return { ok: false, form, errorKey: "chains.errHop0Gateway" };
  }

  const recommendedIpv6Applied = applyMovedHopL4Ipv6Default(
    next,
    moved,
    fromIdx,
    toIdx,
    nodes,
    cores
  );
  const norm = normalizeHops(next);
  return {
    ok: true,
    form: { ...form, hops: norm.hops },
    ...buildPaletteInsertNotice(norm.normalizedWg0, recommendedIpv6Applied, lang)
  };
}

export function tryRemoveHop(form: ChainFormState, idx: number): PuzzleMutationResult {
  if (form.hops.length <= 1) {
    return { ok: false, form, errorKey: "chains.errHopCount" };
  }
  const next = form.hops.filter((_, i) => i !== idx);
  if (next[0]?.kind !== "node") {
    return { ok: false, form, errorKey: "chains.errHop0Gateway" };
  }
  const norm = normalizeHops(next);
  return {
    ok: true,
    form: { ...form, hops: norm.hops },
    noticeKey: norm.normalizedWg0 ? "chains.wg0AutoNormalizedNotice" : undefined
  };
}

export function tryUpdateHop(
  form: ChainFormState,
  idx: number,
  updated: ChainHopFormItem,
  nodes?: NodeDTO[],
  lang: Lang = "en",
  cores?: CoreSpecDTO[]
): PuzzleMutationResult {
  if (idx === 0 && updated.kind !== "node") {
    return { ok: false, form, errorKey: "chains.errHop0Gateway" };
  }
  if (
    updated.kind === "node" &&
    updated.transit_family === "wg0" &&
    isWg0ForbiddenAt(form.hops, idx)
  ) {
    return { ok: false, form, errorKey: "chains.errWg0AfterGateway" };
  }
  const prevHop = form.hops[idx];
  const next = form.hops.map((h, i) => (i === idx ? updated : h));

  let recommendedIpv6Applied = false;
  if (nodes) {
    const wasL4 = isHopL4Passthrough(prevHop, nodes, cores);
    const nowL4 = isHopL4Passthrough(updated, nodes, cores);
    if (
      !wasL4 &&
      nowL4 &&
      idx + 1 < next.length &&
      next[idx + 1]?.kind === "node" &&
      next[idx + 1].transit_family === "ipv4"
    ) {
      next[idx + 1] = { ...next[idx + 1], transit_family: "ipv6" };
      recommendedIpv6Applied = true;
    }
  }

  const norm = normalizeHops(next);
  return {
    ok: true,
    form: { ...form, hops: norm.hops },
    noticeKey: norm.normalizedWg0 ? "chains.wg0AutoNormalizedNotice" : undefined,
    noticeMessage:
      !norm.normalizedWg0 && recommendedIpv6Applied
        ? translateChainsL4(lang, "recommendedIpv6AutoNotice")
        : undefined
  };
}

function validateNodeHop(
  hop: ChainHopFormItem,
  idx: number,
  prevIsGateway: boolean,
  seenNodes: Set<number>,
  t: TranslateFn
): string | null {
  const nodeId = Number(hop.node_id);
  if (!hop.node_id.trim() || !Number.isInteger(nodeId) || nodeId <= 0) {
    return t("chains.errHopNodeRequired", { index: idx + 1 });
  }
  if (seenNodes.has(nodeId)) {
    return t("chains.errDuplicateHopNode");
  }
  seenNodes.add(nodeId);
  if (prevIsGateway && hop.transit_family === "wg0") {
    return t("chains.errWg0AfterGateway");
  }
  return null;
}

function validateGatewayHop(
  hop: ChainHopFormItem,
  idx: number,
  seenGateways: Set<number>,
  t: TranslateFn
): string | null {
  const gwId = Number(hop.gateway_id);
  if (!hop.gateway_id.trim() || !Number.isInteger(gwId) || gwId <= 0) {
    return t("chains.errHopGatewayRequired", { index: idx + 1 });
  }
  if (seenGateways.has(gwId)) {
    return t("chains.errDuplicateGateway");
  }
  seenGateways.add(gwId);
  return null;
}

function validateEntryPort(rawPort: string, t: TranslateFn): string | null {
  const trimmed = rawPort.trim();
  if (trimmed === "") {
    return null;
  }
  if (!/^\d+$/.test(trimmed)) {
    return t("chains.errEntryPortRange");
  }
  const port = Number(trimmed);
  if (!Number.isInteger(port) || port < 0 || port > 65535) {
    return t("chains.errEntryPortRange");
  }
  return null;
}

function validateChainEgress(
  form: ChainFormState,
  seenGateways: Set<number>,
  t: TranslateFn
): string | null {
  if (form.egress_mode !== "gateway") {
    return null;
  }
  const gwId = Number(form.gateway_id);
  if (!form.gateway_id.trim() || !Number.isInteger(gwId) || gwId <= 0) {
    return t("chains.errGatewayRequired");
  }
  if (seenGateways.has(gwId)) {
    return t("chains.errGatewayConflictsEgress");
  }
  return null;
}

export function validateChainForm(
  form: ChainFormState,
  t: TranslateFn,
  options?: { nodes?: NodeDTO[]; lang?: Lang; cores?: CoreSpecDTO[] }
): string | null {
  if (form.hops.length < 1 || form.hops.length > MAX_CHAIN_HOPS) {
    return t("chains.errHopCount");
  }
  if (form.hops[0]?.kind !== "node") {
    return t("chains.errHop0Gateway");
  }
  const seenNodes = new Set<number>();
  const seenGateways = new Set<number>();
  for (let i = 0; i < form.hops.length; i += 1) {
    const hop = form.hops[i];
    const prevIsGateway = i > 0 && form.hops[i - 1]?.kind === "gateway";
    const err =
      hop.kind === "gateway"
        ? validateGatewayHop(hop, i, seenGateways, t)
        : validateNodeHop(hop, i, prevIsGateway, seenNodes, t);
    if (err) {
      return err;
    }
  }
  const portErr = validateEntryPort(form.entry_port, t);
  if (portErr) {
    return portErr;
  }
  const egressErr = validateChainEgress(form, seenGateways, t);
  if (egressErr) {
    return egressErr;
  }
  if (options?.nodes?.length) {
    const l4 = analyzeChainL4Topology(
      form.hops,
      options.nodes,
      options.cores,
      options.lang ?? "en"
    );
    return l4.error?.message ?? null;
  }
  return null;
}

function buildChainHopsPayload(
  hops: ChainHopFormItem[],
  previousChain?: ChainDTO | null
): ChainHopInput[] {
  return hops.map((hop, idx) => {
    if (hop.kind === "gateway") {
      return {
        hop_order: idx,
        kind: "gateway",
        gateway_id: Number(hop.gateway_id),
        transit_family: "auto"
      };
    }
    const nodeId = Number(hop.node_id);
    const prevHop = previousChain?.hops.find((h) => h.hop_order === idx);
    const prevWasSameNode = prevHop && prevHop.kind === "node" && prevHop.node_id === nodeId;
    const rawUuid = hop.transit_uuid.trim();
    const preservedUuid =
      idx > 0 && rawUuid && (prevWasSameNode || !previousChain) ? rawUuid : undefined;
    return {
      hop_order: idx,
      kind: "node",
      node_id: nodeId,
      transit_family:
        idx === 0 ? "ipv4" : hop.transit_family === "auto" ? "ipv4" : hop.transit_family,
      ...(preservedUuid ? { transit_uuid: preservedUuid } : {})
    };
  });
}

export function buildChainCreatePayload(form: ChainFormState): ChainCreateInput {
  const rawPort = form.entry_port.trim();
  const entryPort = rawPort === "" ? 0 : Number(rawPort);
  const payload: ChainCreateInput = {
    name: form.name.trim(),
    label: form.label.trim() || undefined,
    entry_port: entryPort,
    egress_mode: form.egress_mode,
    enabled: form.enabled,
    hops: buildChainHopsPayload(form.hops)
  };
  if (form.egress_mode === "gateway") {
    payload.gateway_id = Number(form.gateway_id);
  }
  return payload;
}

export function buildChainPatchPayload(
  form: ChainFormState,
  previousChain?: ChainDTO | null
): ChainPatchInput {
  const rawPort = form.entry_port.trim();
  const entryPort = rawPort === "" ? 0 : Number(rawPort);
  return {
    name: form.name.trim(),
    label: form.label.trim(),
    entry_port: entryPort,
    egress_mode: form.egress_mode,
    gateway_id: form.egress_mode === "gateway" ? Number(form.gateway_id) : null,
    enabled: form.enabled,
    hops: buildChainHopsPayload(form.hops, previousChain)
  };
}

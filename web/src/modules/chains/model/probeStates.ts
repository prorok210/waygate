import type { Schemas } from '@/api/types';
import { formatHostPort } from '@/common/format';
import { getNodeCoreType } from './chainDraft';
import { DEFAULT_PUBLIC_PORT, resolveHopDisplayPort } from './chainEntryPort';
import { resolveTerminatingHopIdx } from './graphValidation';

export const CHAIN_HIGH_LATENCY_MS = 250;

export type InlineProbeState =
  'idle' | 'probing' | 'ok' | 'degraded' | 'fail' | 'skipped-wg0' | 'skipped-fail';

/**
 * Resolves the inter-hop probe entry for edge `edgeIndex` (connecting Hop `edgeIndex - 1` → Hop `edgeIndex`,
 * where `edgeIndex >= 1`). Real `waygated` sets `hop_order = to.hop.HopOrder` (1-based: 1, 2, ...);
 * 0-based fixtures start at `hop_order = 0`.
 */
export function findInterHopProbe(
  probeResult: Schemas['ChainProbeResultDTO'] | null | undefined,
  edgeIndex: number,
): Schemas['ChainHopProbeResultDTO'] | undefined {
  if (!probeResult || edgeIndex < 1) return undefined;
  const zeroBased = probeResult.hops.some((h) => h.hop_order === 0);
  const targetOrder = zeroBased ? edgeIndex - 1 : edgeIndex;
  return probeResult.hops.find((h) => h.hop_order === targetOrder);
}

export function isProbeHopDegraded(probe?: Schemas['ChainHopProbeResultDTO'] | null): boolean {
  return Boolean(probe && probe.ok && (probe.degraded || probe.status === 'degraded'));
}

export function formatTransitFamilyLabel(family: string, privateLabel: string): string {
  return family === 'wg0' ? privateLabel : family;
}

export function formatHopProbeFamily(
  family: string,
  probe: Schemas['ChainHopProbeResultDTO'] | null | undefined,
  privateLabel: string,
): string {
  const baseLabel = formatTransitFamilyLabel(family, privateLabel);
  if (isProbeHopDegraded(probe)) {
    const activeInbound = probe?.active_transit_inbound_tag?.trim() ?? '';
    const primaryInbound = probe?.transit_inbound_tag?.trim() || 'primary';
    if (probe?.fallback_transit_inbound_tag && activeInbound && activeInbound !== primaryInbound) {
      return `${baseLabel} · ${primaryInbound} → ${activeInbound}`;
    }
    if (probe?.active_family) {
      return `${baseLabel} → ${formatTransitFamilyLabel(probe.active_family, privateLabel)}`;
    }
  }
  return baseLabel;
}

export function isProbeResultDegraded(result?: Schemas['ChainProbeResultDTO'] | null): boolean {
  if (!result || !result.ok) return false;
  return Boolean(
    result.degraded || result.status === 'degraded' || result.hops.some((h) => isProbeHopDegraded(h)),
  );
}

export function summarizeDegradedProbeError(result?: Schemas['ChainProbeResultDTO'] | null): string {
  if (!result || !isProbeResultDegraded(result)) return '';
  return (
    result.hops.find((h) => isProbeHopDegraded(h) && Boolean(h.error?.trim()))?.error || result.error || ''
  );
}

export function resolveHopProbeState(
  probing: boolean,
  probe?: Schemas['ChainHopProbeResultDTO'],
): InlineProbeState {
  if (probing) return 'probing';
  if (!probe) return 'idle';
  if (probe.skipped) {
    return probe.ok ? 'skipped-wg0' : 'skipped-fail';
  }
  if (!probe.ok) return 'fail';
  if (isProbeHopDegraded(probe)) return 'degraded';
  return probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? 'degraded' : 'ok';
}

export function resolveEgressProbeState(
  probing: boolean,
  gatewayProbe?: Schemas['ChainProbeResultDTO']['gateway_probe'],
): InlineProbeState {
  if (probing) return 'probing';
  if (!gatewayProbe) return 'idle';
  if (!gatewayProbe.ok && gatewayProbe.error?.startsWith('skipped:')) {
    return 'skipped-fail';
  }
  if (!gatewayProbe.ok) return 'fail';
  return gatewayProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? 'degraded' : 'ok';
}

export function stateToDataAttr(state: InlineProbeState): string {
  if (state === 'skipped-wg0' || state === 'skipped-fail') {
    return 'skipped';
  }
  return state;
}

export function computeTotalProbeRtt(result: Schemas['ChainProbeResultDTO']): number {
  if (result.gateway_probe && result.gateway_probe.rtt_ms > 0) {
    return result.gateway_probe.rtt_ms;
  }
  return result.hops.reduce((acc, hop) => acc + (hop.rtt_ms > 0 ? hop.rtt_ms : 0), 0);
}

export interface ProbeRowItem {
  id: string;
  hopLabel: string;
  isTerminating: boolean;
  entityName: string;
  entitySubtitle: string;
  roleAndTransit: string;
  rttDisplay: string;
  rttTone: 'ok' | 'warn' | 'crit' | 'muted';
  statusVariant: 'pass' | 'degraded' | 'skipped' | 'skipped_relay' | 'failed';
  detailText: string;
}

export interface ProbeRowLabels {
  timeout: string;
  roleRelay: (family: string) => string;
  roleTermination: (family: string) => string;
  roleTransit: (family: string) => string;
  roleDirectTermination: string;
  roleBlackhole: string;
  roleGatewayEgress: string;
  detailPassthrough: string;
  detailAccounting: string;
  detailSkippedCheck: string;
  detailVerified: string;
  detailDirectAccounting: string;
  detailGatewayReachable: string;
  detailEgressIp: (ip: string) => string;
  detailFailed: string;
  detailGatewayFailed: string;
  stageHandshake: string;
  stagePayloadStall: string;
  stagePayloadStallBytes: (bytes: number) => string;
  stagePayloadError: string;
  egressGatewayFallback: string;
  privateOverlay: string;
  unitMs?: string;
}

function formatHopFailureDetail(
  edge: Schemas['ChainHopProbeResultDTO'],
  fallbackError: string,
  labels: ProbeRowLabels,
): string {
  const base = edge.error || fallbackError || labels.detailFailed;
  if (edge.failure_stage === 'payload') {
    if (edge.payload_stall) {
      const prefix =
        typeof edge.bytes_read === 'number' && edge.bytes_read > 0
          ? labels.stagePayloadStallBytes(edge.bytes_read)
          : labels.stagePayloadStall;
      return `${prefix} · ${base}`;
    }
    return `${labels.stagePayloadError} · ${base}`;
  }
  if (edge.failure_stage === 'handshake') {
    return `${labels.stageHandshake} · ${base}`;
  }
  return base;
}

function formatHopDegradedDetail(edge: Schemas['ChainHopProbeResultDTO'], labels: ProbeRowLabels): string {
  const base = edge.error || edge.target || labels.detailVerified;
  if (edge.primary_failure_stage === 'payload' && edge.primary_payload_stall) {
    const prefix =
      typeof edge.primary_bytes_read === 'number' && edge.primary_bytes_read > 0
        ? labels.stagePayloadStallBytes(edge.primary_bytes_read)
        : labels.stagePayloadStall;
    return `${prefix} · ${base}`;
  }
  return base;
}

export function buildProbeRows(
  chain: Schemas['ChainDTO'],
  probeResult: Schemas['ChainProbeResultDTO'] | null,
  nodesById: ReadonlyMap<number, Schemas['NodeDTO']>,
  gatewaysById: ReadonlyMap<number, Schemas['GatewayDTO']>,
  labels: ProbeRowLabels,
): ProbeRowItem[] {
  if (!probeResult) return [];
  const unitMs = labels.unitMs ?? 'ms';

  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const terminatingHopIdx = resolveTerminatingHopIdx(
    sortedHops.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
    nodesById,
  );
  const items: ProbeRowItem[] = [];

  if (probeResult.hops.length > 0) {
    const zeroBased = probeResult.hops.some((h) => h.hop_order === 0);
    for (const edge of probeResult.hops) {
      const fromHopIdx = zeroBased ? edge.hop_order : Math.max(0, edge.hop_order - 1);
      const fromHop = sortedHops[fromHopIdx];
      const fromNode = edge.from_node_id !== null ? nodesById.get(edge.from_node_id) : undefined;
      const fromCore =
        edge.from_kind === 'gateway'
          ? (gatewaysById.get(edge.from_gateway_id ?? -1)?.protocol ?? 'gateway')
          : getNodeCoreType(fromNode);

      const isTerm = fromHopIdx === terminatingHopIdx;
      const isRelay = edge.from_kind === 'node' && fromCore === 'haproxy';
      const isSkippedRelay = edge.ok && Boolean(edge.skipped) && isRelay;

      const entityName =
        edge.from_node_name ||
        edge.from_gateway_name ||
        fromHop?.node_name ||
        fromHop?.gateway_name ||
        `Hop ${fromHopIdx}`;

      const isDegraded = isProbeHopDegraded(edge);
      const familyDisplay = formatHopProbeFamily(edge.transit_family, edge, labels.privateOverlay);
      const entitySubtitle = `${edge.target || '—'} · ${fromCore}`;
      const roleAndTransit = isRelay
        ? labels.roleRelay(familyDisplay)
        : isTerm
          ? labels.roleTermination(familyDisplay)
          : labels.roleTransit(familyDisplay);

      const rttDisplay = !edge.ok
        ? labels.timeout
        : isSkippedRelay || (edge.skipped && edge.rtt_ms <= 0)
          ? '—'
          : `${edge.rtt_ms} ${unitMs}`;

      const rttTone: ProbeRowItem['rttTone'] = !edge.ok
        ? 'crit'
        : isDegraded
          ? 'warn'
          : isSkippedRelay
            ? 'muted'
            : edge.skipped && edge.rtt_ms <= 0
              ? 'warn'
              : edge.rtt_ms >= CHAIN_HIGH_LATENCY_MS
                ? 'warn'
                : 'ok';

      const statusVariant: ProbeRowItem['statusVariant'] = !edge.ok
        ? 'failed'
        : isDegraded
          ? 'degraded'
          : edge.skipped
            ? isRelay
              ? 'skipped_relay'
              : 'skipped'
            : 'pass';

      const detailText = !edge.ok
        ? formatHopFailureDetail(edge, probeResult.error ?? '', labels)
        : isDegraded
          ? formatHopDegradedDetail(edge, labels)
          : isRelay
            ? labels.detailPassthrough
            : isTerm
              ? labels.detailAccounting
              : edge.skipped
                ? labels.detailSkippedCheck
                : edge.target || labels.detailVerified;

      items.push({
        id: `hop-edge-${edge.hop_order}`,
        hopLabel: `Hop ${fromHopIdx}`,
        isTerminating: isTerm,
        entityName,
        entitySubtitle,
        roleAndTransit,
        rttDisplay,
        rttTone,
        statusVariant,
        detailText,
      });
    }
  } else if (sortedHops.length === 1 && !probeResult.gateway_probe) {
    const singleHop = sortedHops[0];
    const node = singleHop && singleHop.node_id !== null ? nodesById.get(singleHop.node_id) : undefined;
    const host = node ? node.public_ipv4 || node.public_ipv6 || '' : '';
    const port = node
      ? resolveHopDisplayPort({
          node,
          hopIndex: 0,
          entryPort: chain.entry_port,
          clientInboundTag: chain.client_inbound_tag,
        }).port
      : chain.entry_port > 0
        ? chain.entry_port
        : DEFAULT_PUBLIC_PORT;
    items.push({
      id: 'hop-single-0',
      hopLabel: 'Hop 0',
      isTerminating: terminatingHopIdx === 0,
      entityName: node?.name ?? singleHop?.node_name ?? 'Hop 0',
      entitySubtitle: `${formatHostPort(host, port) || '—'} · ${getNodeCoreType(node)}`,
      roleAndTransit: chain.egress_mode === 'blackhole' ? labels.roleBlackhole : labels.roleDirectTermination,
      rttDisplay: probeResult.ok ? `0 ${unitMs}` : labels.timeout,
      rttTone: probeResult.ok ? 'ok' : 'crit',
      statusVariant: probeResult.ok ? 'pass' : 'failed',
      detailText: probeResult.ok ? labels.detailDirectAccounting : probeResult.error || labels.detailFailed,
    });
  }

  if (probeResult.gateway_probe) {
    const gwProbe = probeResult.gateway_probe;
    const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
    const gwHost = gw?.summary?.host || gwProbe.egress_ip || '';
    const gwPort = gw?.summary?.port ?? DEFAULT_PUBLIC_PORT;
    const gwProto = gw?.protocol ?? 'gateway';
    const hopIdx = Math.max(0, sortedHops.length - 1);

    items.push({
      id: 'egress-gateway-probe',
      hopLabel: probeResult.hops.length > 0 ? `Hop ${hopIdx}` : labels.roleGatewayEgress,
      isTerminating: false,
      entityName: gw?.name ?? labels.egressGatewayFallback,
      entitySubtitle: `${formatHostPort(gwHost, gwPort) || '—'} · ${gwProto}`,
      roleAndTransit: labels.roleGatewayEgress,
      rttDisplay: gwProbe.ok ? `${gwProbe.rtt_ms} ${unitMs}` : labels.timeout,
      rttTone: gwProbe.ok ? (gwProbe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? 'warn' : 'ok') : 'crit',
      statusVariant: gwProbe.ok ? 'pass' : 'failed',
      detailText: gwProbe.ok
        ? gwProbe.egress_ip
          ? labels.detailEgressIp(gwProbe.egress_ip)
          : labels.detailGatewayReachable
        : gwProbe.error || probeResult.error || labels.detailGatewayFailed,
    });
  }

  return items;
}

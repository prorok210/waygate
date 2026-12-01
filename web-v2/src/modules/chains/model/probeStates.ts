import type { ChainDTO, ChainHopProbeResultDTO, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { getNodeCoreType } from './chainDraft';
import { resolveTerminatingHopIdx } from './graphValidation';

export const CHAIN_HIGH_LATENCY_MS = 250;

export type InlineProbeState =
  'idle' | 'probing' | 'ok' | 'degraded' | 'fail' | 'skipped-wg0' | 'skipped-fail';

export function resolveHopProbeState(probing: boolean, probe?: ChainHopProbeResultDTO): InlineProbeState {
  if (probing) return 'probing';
  if (!probe) return 'idle';
  if (probe.skipped) {
    return probe.ok ? 'skipped-wg0' : 'skipped-fail';
  }
  if (!probe.ok) return 'fail';
  return probe.rtt_ms >= CHAIN_HIGH_LATENCY_MS ? 'degraded' : 'ok';
}

export function resolveEgressProbeState(
  probing: boolean,
  gatewayProbe?: ChainProbeResultDTO['gateway_probe'],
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

export function computeTotalProbeRtt(result: ChainProbeResultDTO): number {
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
  statusVariant: 'pass' | 'skipped' | 'skipped_relay' | 'failed';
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
  egressGatewayFallback: string;
}

export function buildProbeRows(
  chain: ChainDTO,
  probeResult: ChainProbeResultDTO | null,
  nodesById: ReadonlyMap<number, NodeDTO>,
  gatewaysById: ReadonlyMap<number, GatewayDTO>,
  labels: ProbeRowLabels,
): ProbeRowItem[] {
  if (!probeResult) return [];

  const sortedHops = [...chain.hops].sort((a, b) => a.hop_order - b.hop_order);
  const terminatingHopIdx = resolveTerminatingHopIdx(
    sortedHops.map((h) => ({ kind: h.kind, nodeId: h.node_id })),
    nodesById,
  );
  const items: ProbeRowItem[] = [];

  if (probeResult.hops.length > 0) {
    for (const edge of probeResult.hops) {
      const fromHop = sortedHops[edge.hop_order];
      const fromNode = edge.from_node_id !== null ? nodesById.get(edge.from_node_id) : undefined;
      const fromCore =
        edge.from_kind === 'gateway'
          ? (gatewaysById.get(edge.from_gateway_id ?? -1)?.protocol ?? 'gateway')
          : getNodeCoreType(fromNode);

      const isTerm = edge.hop_order === terminatingHopIdx;
      const isRelay = edge.from_kind === 'node' && fromCore === 'haproxy';
      const isSkippedRelay = edge.ok && Boolean(edge.skipped) && isRelay;

      const entityName =
        edge.from_node_name ||
        edge.from_gateway_name ||
        fromHop?.node_name ||
        fromHop?.gateway_name ||
        `Hop ${edge.hop_order}`;

      const entitySubtitle = `${edge.target || '—'} · ${fromCore}`;
      const roleAndTransit = isRelay
        ? labels.roleRelay(edge.transit_family)
        : isTerm
          ? labels.roleTermination(edge.transit_family)
          : labels.roleTransit(edge.transit_family);

      const rttDisplay = !edge.ok
        ? labels.timeout
        : isSkippedRelay || (edge.skipped && edge.rtt_ms <= 0)
          ? '—'
          : `${edge.rtt_ms} ms`;

      const rttTone: ProbeRowItem['rttTone'] = !edge.ok
        ? 'crit'
        : isSkippedRelay
          ? 'muted'
          : edge.skipped && edge.rtt_ms <= 0
            ? 'warn'
            : edge.rtt_ms >= CHAIN_HIGH_LATENCY_MS
              ? 'warn'
              : 'ok';

      const statusVariant: ProbeRowItem['statusVariant'] = !edge.ok
        ? 'failed'
        : edge.skipped
          ? isRelay
            ? 'skipped_relay'
            : 'skipped'
          : 'pass';

      const detailText = !edge.ok
        ? edge.error || probeResult.error || labels.detailFailed
        : isRelay
          ? labels.detailPassthrough
          : isTerm
            ? labels.detailAccounting
            : edge.skipped
              ? labels.detailSkippedCheck
              : edge.target || labels.detailVerified;

      items.push({
        id: `hop-edge-${edge.hop_order}`,
        hopLabel: `Hop ${edge.hop_order}`,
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
    const host = node ? node.public_ipv4 || node.public_ipv6 || '—' : '—';
    const port = chain.entry_port > 0 ? chain.entry_port : node?.direct_port || 443;
    items.push({
      id: 'hop-single-0',
      hopLabel: 'Hop 0',
      isTerminating: terminatingHopIdx === 0,
      entityName: node?.name ?? singleHop?.node_name ?? 'Hop 0',
      entitySubtitle: `${host}:${port} · ${getNodeCoreType(node)}`,
      roleAndTransit: chain.egress_mode === 'blackhole' ? labels.roleBlackhole : labels.roleDirectTermination,
      rttDisplay: probeResult.ok ? '0 ms' : labels.timeout,
      rttTone: probeResult.ok ? 'ok' : 'crit',
      statusVariant: probeResult.ok ? 'pass' : 'failed',
      detailText: probeResult.ok ? labels.detailDirectAccounting : probeResult.error || labels.detailFailed,
    });
  }

  if (probeResult.gateway_probe) {
    const gwProbe = probeResult.gateway_probe;
    const gw = chain.gateway_id !== null ? gatewaysById.get(chain.gateway_id) : undefined;
    const gwHost = gw?.summary?.host ?? gwProbe.egress_ip ?? '—';
    const gwPort = gw?.summary?.port ?? 443;
    const gwProto = gw?.protocol ?? 'gateway';
    const hopIdx = Math.max(0, sortedHops.length - 1);

    items.push({
      id: 'egress-gateway-probe',
      hopLabel: probeResult.hops.length > 0 ? `Hop ${hopIdx}` : labels.roleGatewayEgress,
      isTerminating: false,
      entityName: gw?.name ?? labels.egressGatewayFallback,
      entitySubtitle: `${gwHost}:${gwPort} · ${gwProto}`,
      roleAndTransit: labels.roleGatewayEgress,
      rttDisplay: gwProbe.ok ? `${gwProbe.rtt_ms} ms` : labels.timeout,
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

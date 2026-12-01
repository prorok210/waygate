import { useMemo } from 'react';
import type {
  ChainEgressMode,
  ChainHopProbeResultDTO,
  ChainHopTransitFamily,
  ChainProbeResultDTO,
  GatewayDTO,
  NodeDTO,
} from '../../api/types';
import { useReducedMotion } from '../../hooks/useReducedMotion';
import { cn } from '../../lib/cn';
import type { ChainHopRole } from './graphValidation';
import { getNodeCoreType } from './graphValidation';
import { HopCapsule } from './HopCapsule';
import type { PatchbayMode } from './patchbayGeometry';
import { computePatchbayGeometry } from './patchbayGeometry';

export interface PatchbayHopSpec {
  key: string;
  hopIndex: number;
  kind: 'node' | 'gateway';
  nodeId: number | null;
  gatewayId: number | null;
  transitFamily: ChainHopTransitFamily;
  role: ChainHopRole;
  fallbackName?: string;
}

export interface WrappingPatchbayProps {
  entryPort: number;
  egressMode: ChainEgressMode;
  egressGatewayId: number | null;
  hops: PatchbayHopSpec[];
  nodesById: ReadonlyMap<number, NodeDTO>;
  gatewaysById: ReadonlyMap<number, GatewayDTO>;
  probeResult?: ChainProbeResultDTO | null;
  mode: PatchbayMode;
  maxPerRow?: number;
  animatePulse?: boolean;
  draggingHopIndex?: number | null;
  dropTargetHopIndex?: number | null;
  className?: string;
}

interface EdgePillView {
  label: string;
  strokeColor: string;
  pillClass: string;
  status: 'unprobed' | 'ok' | 'skipped' | 'failed';
}

function getEdgePillView(
  edgeIndex: number,
  hops: PatchbayHopSpec[],
  egressMode: ChainEgressMode,
  probeResult: ChainProbeResultDTO | null | undefined,
): EdgePillView {
  // Edge 0 connects Entry -> Hop 0 (no ping pill rendered on entry socket unless needed, or simple arrow)
  if (edgeIndex === 0) {
    return {
      label: '',
      strokeColor: '#9D86FF',
      pillClass: 'border-white/14 text-[#A0A4B8]',
      status: 'unprobed',
    };
  }

  const isEgressEdge = edgeIndex === hops.length;
  if (isEgressEdge) {
    if (egressMode === 'blackhole') {
      return {
        label: '',
        strokeColor: '#626780',
        pillClass: 'border-white/14 text-[#A0A4B8]',
        status: 'unprobed',
      };
    }

    const gwProbe = probeResult?.gateway_probe;
    if (gwProbe) {
      if (gwProbe.ok) {
        return {
          label: `${gwProbe.rtt_ms} ms ✓`,
          strokeColor: '#34D399',
          pillClass: 'border-[#34D399]/50 text-[#34D399]',
          status: 'ok',
        };
      }
      return {
        label: 'Failed ✗',
        strokeColor: '#F87171',
        pillClass: 'border-[#F87171]/60 text-[#F87171]',
        status: 'failed',
      };
    }

    return {
      label: '',
      strokeColor: egressMode === 'gateway' || egressMode === 'direct' ? '#34D399' : '#9D86FF',
      pillClass: 'border-[#34D399]/40 text-[#34D399]',
      status: 'unprobed',
    };
  }

  // Inter-hop edge: connects Hop (edgeIndex - 1) -> Hop (edgeIndex)
  const targetHop = hops[edgeIndex];
  const family = targetHop?.transitFamily ?? 'ipv4';
  const hopProbe: ChainHopProbeResultDTO | undefined = probeResult?.hops.find(
    (h) => h.hop_order === edgeIndex - 1,
  );

  if (!hopProbe) {
    return {
      label: family,
      strokeColor: '#9D86FF',
      pillClass: 'border-white/14 text-[#A0A4B8]',
      status: 'unprobed',
    };
  }

  if (!hopProbe.ok) {
    return {
      label: `${family} · Timeout ✗`,
      strokeColor: '#F87171',
      pillClass: 'border-[#F87171]/60 text-[#F87171]',
      status: 'failed',
    };
  }

  if (hopProbe.skipped) {
    return {
      label: hopProbe.rtt_ms > 0 ? `${family} · ${hopProbe.rtt_ms} ms ✓` : `${family} · Skipped`,
      strokeColor: '#9D86FF',
      pillClass:
        hopProbe.rtt_ms > 0 ? 'border-[#34D399]/50 text-[#34D399]' : 'border-[#FBBF24]/45 text-[#FBBF24]',
      status: 'skipped',
    };
  }

  return {
    label: `${family} · ${hopProbe.rtt_ms} ms ✓`,
    strokeColor: '#9D86FF',
    pillClass: 'border-[#34D399]/50 text-[#34D399]',
    status: 'ok',
  };
}

function getEgressPillText(
  egressMode: ChainEgressMode,
  egressGatewayId: number | null,
  gatewaysById: ReadonlyMap<number, GatewayDTO>,
): string {
  if (egressMode === 'blackhole') return 'Blackhole Egress';
  if (egressMode === 'gateway') {
    const gw = egressGatewayId !== null ? gatewaysById.get(egressGatewayId) : undefined;
    return gw ? `Gateway · ${gw.name}` : 'Gateway Egress';
  }
  return 'Direct Egress';
}

export function WrappingPatchbay({
  entryPort,
  egressMode,
  egressGatewayId,
  hops,
  nodesById,
  gatewaysById,
  probeResult,
  mode,
  maxPerRow,
  animatePulse = false,
  draggingHopIndex = null,
  dropTargetHopIndex = null,
  className,
}: WrappingPatchbayProps) {
  const reducedMotion = useReducedMotion();

  const geometry = useMemo(
    () =>
      computePatchbayGeometry({
        hopCount: hops.length,
        mode,
        maxPerRow,
      }),
    [hops.length, mode, maxPerRow],
  );

  const egressLabel = getEgressPillText(egressMode, egressGatewayId, gatewaysById);
  const entryLabel = entryPort > 0 ? `Clients :${entryPort}` : 'Clients :Auto';

  return (
    <div
      data-testid="wrapping-patchbay"
      data-patchbay-mode={geometry.mode}
      className={cn('relative w-full overflow-x-auto', className)}
    >
      <div
        className="relative mx-auto"
        style={{
          width: geometry.width,
          height: geometry.height,
        }}
      >
        {/* SVG connector layer underneath capsules (z-0) and opaque ping pills (z-20) */}
        <svg
          aria-hidden="true"
          width={geometry.width}
          height={geometry.height}
          viewBox={`0 0 ${geometry.width} ${geometry.height}`}
          className="pointer-events-none absolute inset-0 z-0"
        >
          {geometry.connectors.map((conn, idx) => {
            const view = getEdgePillView(conn.edgeIndex, hops, egressMode, probeResult);
            const isReflowAnimated = !reducedMotion;

            return (
              <g key={conn.id}>
                <path
                  d={conn.pathD}
                  fill="none"
                  stroke={view.strokeColor}
                  strokeWidth={1.5}
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  style={
                    isReflowAnimated ? { transition: 'd 240ms cubic-bezier(0.22, 1, 0.36, 1)' } : undefined
                  }
                />
                {animatePulse && !reducedMotion ? (
                  <>
                    <path
                      d={conn.pathD}
                      fill="none"
                      stroke="#4FD1C5"
                      strokeWidth={2}
                      strokeLinecap="round"
                      strokeDasharray="6 18"
                      className="animate-transit-pulse"
                      style={{ animationDelay: `${idx * 220}ms` }}
                    />
                    <circle r={3} fill="#4FD1C5">
                      <animateMotion
                        dur="1.4s"
                        begin={`${(idx * 0.22).toFixed(2)}s`}
                        repeatCount="indefinite"
                        path={conn.pathD}
                      />
                    </circle>
                  </>
                ) : null}
                <polygon points={conn.arrowPoints} fill={view.strokeColor} />
              </g>
            );
          })}
        </svg>

        {/* Layout nodes (Entry pill, HopCapsules, Egress pill) at z-10 */}
        {geometry.nodes.map((layoutNode) => {
          if (layoutNode.kind === 'entry') {
            return (
              <div
                key={layoutNode.id}
                style={{
                  left: layoutNode.x,
                  top: layoutNode.y,
                  width: layoutNode.width,
                  height: layoutNode.height,
                }}
                className="absolute z-10 flex items-center justify-center rounded-full border border-white/14 bg-[#13131D] px-3"
              >
                <span translate="no" className="type-mono-sm truncate text-[#F8FAFC]">
                  {entryLabel}
                </span>
              </div>
            );
          }

          if (layoutNode.kind === 'egress') {
            const isBlackhole = egressMode === 'blackhole';
            return (
              <div
                key={layoutNode.id}
                style={{
                  left: layoutNode.x,
                  top: layoutNode.y,
                  width: layoutNode.width,
                  height: layoutNode.height,
                }}
                className={cn(
                  'absolute z-10 flex items-center justify-center rounded-full border px-3',
                  isBlackhole
                    ? 'border-white/14 bg-[#1B1C26] text-[#A0A4B8]'
                    : 'border-[#34D399]/40 bg-[#102C26] text-[#34D399]',
                )}
              >
                <span translate="no" className="type-meta truncate font-semibold">
                  {egressLabel}
                </span>
              </div>
            );
          }

          const hopIdx = layoutNode.hopIndex ?? 0;
          const hop = hops[hopIdx];
          if (!hop) return null;

          let name = hop.fallbackName || `Hop ${hopIdx}`;
          let coreOrProtocol = 'xray';
          let port: number | null = entryPort > 0 ? entryPort : 443;
          let address = '';

          if (hop.kind === 'node') {
            const node = hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
            if (node) {
              name = node.name;
              coreOrProtocol = getNodeCoreType(node);
              if (coreOrProtocol === 'haproxy') {
                port = entryPort > 0 ? entryPort : 443;
                address = node.public_ipv4 || node.public_ipv6 || node.wg_ip;
              } else {
                port = hopIdx === 0 ? node.direct_port || 443 : node.transit_port || 8444;
                if (hop.transitFamily === 'wg0') {
                  address = node.wg_ip || node.public_ipv4;
                } else if (hop.transitFamily === 'ipv6') {
                  address = node.public_ipv6 || node.public_ipv4;
                } else {
                  address = node.public_ipv4 || node.public_ipv6;
                }
              }
            }
          } else {
            const gw = hop.gatewayId !== null ? gatewaysById.get(hop.gatewayId) : undefined;
            if (gw) {
              name = gw.name;
              coreOrProtocol = gw.protocol;
              port = gw.summary?.port ?? 443;
              address = gw.summary?.host ?? '';
            } else {
              coreOrProtocol = 'gateway';
              port = null;
            }
          }

          return (
            <div
              key={hop.key}
              style={{
                left: layoutNode.x,
                top: layoutNode.y,
                width: layoutNode.width,
                height: layoutNode.height,
              }}
              className="absolute z-10"
            >
              <HopCapsule
                hopIndex={hopIdx}
                kind={hop.kind}
                role={hop.role}
                name={name}
                coreOrProtocol={coreOrProtocol}
                port={port}
                address={address}
                isBlackhole={egressMode === 'blackhole' && hopIdx === hops.length - 1}
                isDragging={draggingHopIndex === hopIdx}
                isDropTarget={dropTargetHopIndex === hopIdx}
              />
            </div>
          );
        })}

        {/* Opaque #13131D Ping / Transit Pills at z-20 centered cleanly over the SVG line */}
        {geometry.connectors.map((conn) => {
          const view = getEdgePillView(conn.edgeIndex, hops, egressMode, probeResult);
          if (!view.label) return null;

          return (
            <div
              key={`pill-${conn.id}`}
              data-testid={`patchbay-ping-pill-${conn.edgeIndex}`}
              style={{
                left: conn.pillX,
                top: conn.pillY,
              }}
              className={cn(
                'type-mono-sm pointer-events-none absolute z-20 -translate-x-1/2 -translate-y-1/2 rounded-full border bg-[#13131D] px-2.5 py-0.5 whitespace-nowrap',
                view.pillClass,
              )}
            >
              {view.label}
            </div>
          );
        })}
      </div>
    </div>
  );
}

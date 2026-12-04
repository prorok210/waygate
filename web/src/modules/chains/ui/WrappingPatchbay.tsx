import { useMemo } from 'react';
import type { ChainEgressMode, ChainProbeResultDTO, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { useI18n } from '@/i18n';
import { getNodeCoreType } from '../model/chainDraft';
import { type PatchbayHopSpec, getEdgePillView } from '../model/edgePillView';
import type { PatchbayMode } from '../model/patchbayGeometry';
import { computePatchbayGeometry } from '../model/patchbayGeometry';
import { stateToDataAttr } from '../model/probeStates';
import { HopCapsule } from './HopCapsule';

export type { PatchbayHopSpec } from '../model/edgePillView';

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
  const { t } = useI18n();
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

  const egressLabel =
    egressMode === 'blackhole'
      ? t('chains.egressBlackholeFull')
      : egressMode === 'gateway'
        ? egressGatewayId !== null && gatewaysById.has(egressGatewayId)
          ? `${t('chains.egressGateway')} · ${gatewaysById.get(egressGatewayId)?.name}`
          : t('chains.egressGatewayFull')
        : t('chains.egressDirectFull');

  const entryLabel = t('chains.clientsEntry', { port: entryPort > 0 ? `:${entryPort}` : ':Auto' });

  const connectorViews = useMemo(() => {
    const labels = {
      probing: t('chains.probingStatus'),
      failedShort: t('chains.probeFailedShort'),
      timeout: t('chains.probeTimeout'),
      skipped: t('chains.probeStatusSkipped'),
      skippedFail: t('chains.inlineProbeSkippedFail'),
    };
    return geometry.connectors.map((conn) => ({
      conn,
      view: getEdgePillView(conn.edgeIndex, hops, egressMode, probeResult, animatePulse, labels),
    }));
  }, [geometry.connectors, hops, egressMode, probeResult, animatePulse, t]);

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
          {connectorViews.map(({ conn, view }, idx) => (
            <g
              key={conn.id}
              data-probe-hop={view.probeHopAttr}
              data-probe-state={stateToDataAttr(view.probeState)}
              data-probe-detail={view.probeState}
            >
              <path
                d={conn.pathD}
                fill="none"
                stroke={view.strokeColor}
                strokeWidth={1.5}
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeDasharray={view.dashed ? '5 4' : undefined}
                style={!reducedMotion ? { transition: 'd 240ms cubic-bezier(0.22, 1, 0.36, 1)' } : undefined}
              />
              {animatePulse && !reducedMotion ? (
                <>
                  <path
                    d={conn.pathD}
                    fill="none"
                    stroke="var(--color-series-teal)"
                    strokeWidth={2}
                    strokeLinecap="round"
                    strokeDasharray="6 18"
                    className="animate-transit-pulse"
                    style={{ animationDelay: `${idx * 220}ms` }}
                  />
                  <circle r={3} fill="var(--color-series-teal)">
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
          ))}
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
                className="absolute z-10 flex items-center justify-center rounded-full border border-line-rim bg-capsule px-3"
              >
                <span translate="no" className="type-mono-sm truncate text-fg">
                  {entryLabel}
                </span>
              </div>
            );
          }

          if (layoutNode.kind === 'egress') {
            const isBlackhole = egressMode === 'blackhole';
            const egressIp = !animatePulse ? probeResult?.gateway_probe?.egress_ip : '';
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
                  'absolute z-10 flex items-center justify-center gap-1.5 rounded-full border px-3',
                  isBlackhole
                    ? 'border-line-rim bg-muted-tint text-fg-secondary'
                    : 'border-ok/40 bg-ok-tint text-ok',
                )}
              >
                <span translate="no" className="type-meta truncate font-semibold">
                  {egressIp ? `${egressLabel} · ${egressIp}` : egressLabel}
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
              } else if (hopIdx === 0) {
                port = node.direct_port || 443;
                address = node.public_ipv4 || node.public_ipv6;
              } else {
                port = node.transit_port || 8444;
                if (hop.transitFamily === 'wg0') {
                  address = node.wg_ip || node.public_ipv4;
                } else if (hop.transitFamily === 'ipv6' || hop.transitFamily === 'ipv6_prefer') {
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

        {/* Opaque capsule-surface Ping / Transit Pills at z-20 centered over the SVG line */}
        {connectorViews.map(({ conn, view }) => {
          if (!view.label) return null;

          return (
            <div
              key={`pill-${conn.id}`}
              data-testid={`patchbay-ping-pill-${conn.edgeIndex}`}
              data-probe-state={stateToDataAttr(view.probeState)}
              style={{
                left: conn.pillX,
                top: conn.pillY,
              }}
              className={cn(
                'type-mono-sm pointer-events-none absolute z-20 -translate-x-1/2 -translate-y-1/2 rounded-full border bg-capsule px-2.5 py-0.5 whitespace-nowrap',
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

import { useMemo } from 'react';
import { DragOverlay, type DropAnimation } from '@dnd-kit/core';
import type { GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { CoreHaproxy, CoreXray, EgressBlackhole, GatewayHex, getPillLabelClass } from '@/common/ui';
import { useI18n } from '@/i18n';
import { CANVAS_HOP_WIDTH } from '../model/canvasLayout';
import type { ChainDraft, GraphAnalysis } from '../model/chainDraft';
import { getNodeCoreType, parseHAProxyCoreConfig } from '../model/chainDraft';
import type { ChainDragItemData } from '../model/dragHelpers';

const TRACK_DROP_ANIMATION: DropAnimation = {
  duration: 150,
  easing: 'cubic-bezier(0.2, 0, 0, 1)',
};

export interface ChainDragOverlayProps {
  activeDrag: ChainDragItemData | null;
  draft: ChainDraft;
  analysis: GraphAnalysis;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  canvasScale: number;
}

export function ChainDragOverlay({
  activeDrag,
  draft,
  analysis,
  nodes,
  gateways,
  canvasScale,
}: ChainDragOverlayProps) {
  const { t } = useI18n();
  const reducedMotion = useReducedMotion();

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const supportsWebAnimations =
    typeof Element !== 'undefined' && typeof Element.prototype.animate === 'function';
  const dropAnimation =
    !reducedMotion && supportsWebAnimations && activeDrag?.source === 'track' ? TRACK_DROP_ANIMATION : null;

  const renderContent = () => {
    if (!activeDrag) return null;

    if (activeDrag.source === 'track') {
      const idx = draft.hops.findIndex((h) => h.clientKey === activeDrag.hopKey);
      const hop = idx >= 0 ? draft.hops[idx] : undefined;
      if (!hop) return null;

      const role = analysis.hopRoles[idx] ?? 'egress';
      const isTerminating = role === 'client_termination';
      const isBlackhole = draft.egressMode === 'blackhole' && idx === draft.hops.length - 1;
      const selectedNode = hop.kind === 'node' && hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
      const selectedGateway =
        hop.kind === 'gateway' && hop.gatewayId !== null ? gatewaysById.get(hop.gatewayId) : undefined;
      const coreType = getNodeCoreType(selectedNode);

      const roleLabel =
        role === 'client_termination'
          ? t('chains.clientTermination')
          : role === 'entry_relay'
            ? t('chains.entryRelay')
            : isBlackhole
              ? t('chains.egressDropRole')
              : t('chains.egressRole');

      const targetLabel = selectedNode
        ? selectedNode.name
        : selectedGateway
          ? selectedGateway.name
          : hop.kind === 'gateway'
            ? t('chains.selectGatewayPlaceholder')
            : t('chains.selectNodePlaceholder');

      const metadataLine = selectedNode
        ? `${coreType} · :${
            coreType === 'haproxy'
              ? draft.entryPort > 0
                ? draft.entryPort
                : parseHAProxyCoreConfig(selectedNode).defaultListenPort
              : idx === 0
                ? selectedNode.direct_port || 443
                : selectedNode.transit_port || 8444
          } · ${selectedNode.public_ipv4 || selectedNode.public_ipv6 || selectedNode.wg_ip || '—'}`
        : selectedGateway
          ? `${selectedGateway.protocol} · :${selectedGateway.summary?.port ?? 443} · ${
              selectedGateway.summary?.host ?? '—'
            }`
          : '—';

      const safeScale = Number.isFinite(canvasScale) && canvasScale > 0 ? canvasScale : 1;
      const scaleStyle =
        Math.abs(safeScale - 1) >= 0.001
          ? { width: CANVAS_HOP_WIDTH, transform: `scale(${safeScale})`, transformOrigin: 'top left' }
          : { width: CANVAS_HOP_WIDTH };

      return (
        <div
          data-testid="chain-drag-overlay-hop"
          data-overlay-scale={safeScale.toFixed(2)}
          style={scaleStyle}
          className="pointer-events-none relative flex flex-col gap-2 overflow-hidden rounded-md border border-accent-signal bg-elevated p-3 shadow-overlay"
        >
          {isTerminating ? (
            <span aria-hidden="true" className="absolute inset-x-0 top-0 h-[2px] bg-series-teal" />
          ) : null}

          <div className="flex items-center justify-between gap-2">
            <span
              translate="no"
              className={cn('type-mono-sm font-semibold', isTerminating ? 'text-accent-signal' : 'text-fg')}
            >
              Hop {idx}
            </span>
            <span
              className={cn(
                'waygate-pill inline-flex h-5 items-center gap-1 rounded-full px-2 text-[0.6875rem] leading-none font-medium whitespace-nowrap',
                isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary',
              )}
            >
              {isTerminating ? (
                <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
              ) : null}
              <span className={getPillLabelClass(roleLabel)}>{roleLabel}</span>
            </span>
          </div>

          <div className="flex items-center gap-1.5 rounded-sm border border-line-hairline bg-input px-2.5 py-1.5">
            {isBlackhole ? (
              <EgressBlackhole size={14} className="shrink-0 text-fg-secondary" />
            ) : hop.kind === 'gateway' ? (
              <GatewayHex size={14} className="shrink-0 text-series-orchid" />
            ) : coreType === 'haproxy' ? (
              <CoreHaproxy size={14} className="shrink-0 text-series-orchid" />
            ) : (
              <CoreXray size={14} className="shrink-0 text-series-teal" />
            )}
            <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
              {targetLabel}
            </span>
          </div>

          <span translate="no" className="type-mono-sm truncate text-[0.6875rem] text-fg-muted">
            {metadataLine}
          </span>

          <div className="flex items-center justify-between gap-2 border-t border-line-divider pt-2">
            <span className="type-meta text-[0.6875rem] text-fg-secondary">{t('chains.transitLabel')}</span>
            <span
              translate="no"
              className="waygate-pill mono inline-flex h-5 items-center rounded-full border border-line-hairline bg-input px-2 text-[0.6875rem] leading-none font-medium text-fg-secondary"
            >
              <span
                className={getPillLabelClass(
                  idx === 0 ? t('chains.entryHopBadge') : hop.kind === 'gateway' ? 'auto' : hop.transitFamily,
                )}
              >
                {idx === 0 ? t('chains.entryHopBadge') : hop.kind === 'gateway' ? 'auto' : hop.transitFamily}
              </span>
            </span>
          </div>
        </div>
      );
    }

    if (activeDrag.kind === 'node') {
      const node = nodesById.get(activeDrag.id);
      if (!node) return null;
      const coreType = getNodeCoreType(node);
      const addr = node.wg_ip
        ? `wg0 ${node.wg_ip}`
        : node.public_ipv4 || node.public_domain || node.agent_addr;

      return (
        <div
          data-testid="chain-drag-overlay-catalog"
          data-catalog-kind="node"
          className="pointer-events-none flex min-w-[216px] items-center justify-between gap-2 rounded-md border border-accent-signal bg-elevated px-3 py-2 shadow-overlay"
        >
          <div className="flex min-w-0 flex-col gap-0.5">
            <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
              {node.name}
            </span>
            <div className="flex items-center gap-1.5 text-[0.6875rem] text-fg-muted">
              <span className="inline-flex items-center gap-1">
                {coreType === 'haproxy' ? (
                  <CoreHaproxy size={11} className="text-series-orchid" />
                ) : (
                  <CoreXray size={11} className="text-series-teal" />
                )}
                <span translate="no">{coreType === 'haproxy' ? 'HAProxy' : 'Xray'}</span>
              </span>
              <span translate="no" className="mono truncate">
                · {addr}
              </span>
            </div>
          </div>
        </div>
      );
    }

    const gw = gatewaysById.get(activeDrag.id);
    if (!gw) return null;

    return (
      <div
        data-testid="chain-drag-overlay-catalog"
        data-catalog-kind="gateway"
        className="pointer-events-none flex min-w-[216px] items-center justify-between gap-2 rounded-md border border-series-orchid bg-elevated px-3 py-2 shadow-overlay"
      >
        <div className="flex min-w-0 flex-col gap-0.5">
          <div className="flex items-center gap-1.5">
            <GatewayHex size={13} className="shrink-0 text-series-orchid" />
            <span translate="no" className="type-mono-sm truncate font-semibold text-fg">
              {gw.name}
            </span>
          </div>
          <span translate="no" className="mono truncate text-[0.6875rem] text-fg-muted">
            {gw.protocol} · {gw.summary?.host || gw.last_probe_egress_ip || '—'}
          </span>
        </div>
      </div>
    );
  };

  return (
    <DragOverlay zIndex={55} dropAnimation={dropAnimation}>
      {renderContent()}
    </DragOverlay>
  );
}

import { useMemo, useRef } from 'react';
import type { ReactNode } from 'react';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { BentoDrillButton } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useContainerWidth } from '../hooks/useContainerWidth';
import type { ChainDraft, GraphAnalysis } from '../model/chainDraft';
import { draftFromChain } from '../model/chainDraft';
import { formatChainEntryPortSummary, resolveChainEntryPort } from '../model/chainEntryPort';
import { analyzeChainDraft } from '../model/graphValidation';
import type { PatchbayMode } from '../model/patchbayGeometry';
import { resolvePatchbayMode } from '../model/patchbayGeometry';
import type { PatchbayHopSpec } from './WrappingPatchbay';
import { WrappingPatchbay } from './WrappingPatchbay';

export interface TransitPatchbayProps {
  chain?: Schemas['ChainDTO'] | null;
  draft?: ChainDraft | null;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  probeResult?: Schemas['ChainProbeResultDTO'] | null;
  analysis?: GraphAnalysis;
  title?: string;
  headerAction?: ReactNode;
  onInspect?: () => void;
  animatePulse?: boolean;
  modeOverride?: PatchbayMode;
  maxPerRowOverride?: number;
  draggingHopIndex?: number | null;
  dropTargetHopIndex?: number | null;
  footerSlot?: ReactNode;
  className?: string;
}

export function TransitPatchbay({
  chain,
  draft,
  nodes,
  gateways,
  probeResult,
  analysis: providedAnalysis,
  title,
  headerAction,
  onInspect,
  animatePulse = false,
  modeOverride,
  maxPerRowOverride,
  draggingHopIndex = null,
  dropTargetHopIndex = null,
  footerSlot,
  className,
}: TransitPatchbayProps) {
  const { t } = useI18n();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const measuredWidth = useContainerWidth(containerRef, Boolean(modeOverride));

  const effectiveDraft = useMemo(() => {
    if (draft) return draft;
    if (chain) return draftFromChain(chain);
    return null;
  }, [chain, draft]);

  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const analysis = useMemo(() => {
    if (providedAnalysis) return providedAnalysis;
    if (!effectiveDraft) return null;
    return analyzeChainDraft(effectiveDraft, {
      nodes,
      gateways,
      editingChainId: chain?.id ?? null,
    });
  }, [providedAnalysis, effectiveDraft, nodes, gateways, chain?.id]);

  if (!effectiveDraft || !analysis) {
    return null;
  }

  const hopSpecs: PatchbayHopSpec[] = effectiveDraft.hops.map((hop, idx) => {
    const chainHop = chain?.hops.find((h) => h.hop_order === idx);
    return {
      key: hop.clientKey,
      hopIndex: idx,
      kind: hop.kind,
      nodeId: hop.nodeId,
      gatewayId: hop.gatewayId,
      transitFamily: hop.transitFamily,
      transitInboundTag: hop.transitInboundTag,
      role: analysis.hopRoles[idx] ?? 'egress',
      fallbackName: hop.kind === 'node' ? chainHop?.node_name : chainHop?.gateway_name,
    };
  });

  const resolvedLayout = modeOverride
    ? {
        mode: modeOverride,
        maxPerRow: maxPerRowOverride ?? (modeOverride === 'tablet' ? 3 : modeOverride === 'mobile' ? 1 : 5),
      }
    : resolvePatchbayMode(measuredWidth);

  const headingTitle =
    title ?? (chain ? t('chains.topologyTitle', { name: chain.name }) : t('chains.previewTitle'));

  const egressSummary =
    effectiveDraft.egressMode === 'blackhole'
      ? t('chains.egressBlackholeFull')
      : effectiveDraft.egressMode === 'gateway'
        ? effectiveDraft.gatewayId !== null && gatewaysById.has(effectiveDraft.gatewayId)
          ? `${t('chains.egressGatewayFull')} (${gatewaysById.get(effectiveDraft.gatewayId)?.name})`
          : t('chains.egressGatewayFull')
        : t('chains.egressDirectFull');

  const entryPortInfo = resolveChainEntryPort({
    entryPort: effectiveDraft.entryPort,
    hops: effectiveDraft.hops,
    nodesById,
    clientInboundTag: effectiveDraft.clientInboundTag,
  });
  const entrySummary = formatChainEntryPortSummary(entryPortInfo, t('chains.entryPortDefaultTag'));

  const termSummary =
    analysis.terminatingHopIdx >= 0
      ? t('chains.terminationSummaryNamed', {
          name: analysis.terminatingNode
            ? analysis.terminatingNode.name
            : t('chains.hopBadge', { index: analysis.terminatingHopIdx }),
        })
      : t('chains.terminationSummaryNone');

  return (
    <section
      ref={containerRef}
      aria-label={headingTitle}
      data-testid="transit-patchbay"
      className={cn(
        'waygate-card flex flex-col gap-3 rounded-lg border border-line-hairline bg-input p-4 md:p-5',
        className,
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 translate="no" className="type-heading-display text-fg">
            {headingTitle}
          </h2>
          <span className="type-meta text-fg-secondary">{t('chains.topologyLegend')}</span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {headerAction}
          {onInspect ? (
            <BentoDrillButton
              onClick={onInspect}
              aria-label={t('chains.inspectTopologyAria', { name: effectiveDraft.name || 'chain' })}
            />
          ) : null}
        </div>
      </div>

      <WrappingPatchbay
        entryPort={effectiveDraft.entryPort}
        clientInboundTag={effectiveDraft.clientInboundTag}
        egressMode={effectiveDraft.egressMode}
        egressGatewayId={effectiveDraft.gatewayId}
        hops={hopSpecs}
        nodesById={nodesById}
        gatewaysById={gatewaysById}
        probeResult={probeResult}
        mode={resolvedLayout.mode}
        maxPerRow={maxPerRowOverride ?? resolvedLayout.maxPerRow}
        animatePulse={animatePulse}
        draggingHopIndex={draggingHopIndex}
        dropTargetHopIndex={dropTargetHopIndex}
      />

      <p translate="no" className="type-mono-sm text-fg-muted">
        {t('chains.topologySummarySelected', {
          name: effectiveDraft.name || 'draft',
          entry: entrySummary,
          termination: termSummary,
          egress: egressSummary,
        })}
      </p>

      {footerSlot}
    </section>
  );
}

import { Fragment, useMemo, useState } from 'react';
import { SortableContext, horizontalListSortingStrategy } from '@dnd-kit/sortable';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { useMediaQuery } from '@/common/hooks/useMediaQuery';
import {
  Button,
  Chevron,
  EgressBlackhole,
  GatewayHex,
  InlineAlertBanner,
  Pill,
  Plus,
  StatusCrit,
  StatusOk,
  TextInput,
} from '@/common/ui';
import { useI18n } from '@/i18n';
import {
  CANVAS_EGRESS_WIDTH,
  CANVAS_ENTRY_WIDTH,
  CANVAS_MIN_SCALE,
  CANVAS_PADDING_X,
  computeNaturalCanvasWidth,
} from '../model/canvasLayout';
import {
  resolveCanvasEdgeView,
  resolveCanvasEgressNodeState,
  resolveCanvasHopProbeState,
} from '../model/canvasProbeView';
import { type ChainDraft, type ChainHopDraft, type GraphAnalysis, MAX_CHAIN_HOPS } from '../model/chainDraft';
import { resolveChainEntryPort } from '../model/chainEntryPort';
import { formatLocalizedGraphSummary } from '../model/graphSummary';
import { stateToDataAttr } from '../model/probeStates';
import { CanvasConnectorEdge } from './CanvasConnectorEdge';
import { CanvasHopNode } from './CanvasHopNode';
import { ChainInlineProbeBar } from './ChainInlineProbe';
import { ChainMobileHopList } from './ChainMobileHopList';
import { ZoomableCanvasViewport } from './ZoomableCanvasViewport';

export interface ChainCanvasProps {
  chain?: Schemas['ChainDTO'] | null;
  draft: ChainDraft;
  analysis: GraphAnalysis;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  probeResult?: Schemas['ChainProbeResultDTO'] | null;
  probing?: boolean;
  defaultContainerWidth?: number;
  draggingHopIdx: number | null;
  isDragging: boolean;
  isPaletteDragging?: boolean;
  disableSlotDroppables?: boolean;
  dropSlot: { index: number; state: 'valid' | 'invalid' } | null;
  dropCardIdx: { index: number; state: 'valid' | 'invalid' } | null;
  creatingTransitNodeId?: number | null;
  suppressInitialErrors?: boolean;
  onAddHop: () => void;
  onHopChange: (index: number, next: ChainHopDraft) => void;
  onMoveLeft: (index: number) => void;
  onMoveRight: (index: number) => void;
  onRemoveHop: (index: number) => void;
  onCreateCompatibleTransit?: (nodeId: number) => void;
  onZoomScaleChange?: (scale: number) => void;
  onClearProbe?: (chainId: number) => void;
  canMutate?: boolean;
}

export function ChainCanvas({
  chain = null,
  draft,
  analysis,
  nodes,
  gateways,
  probeResult = null,
  probing = false,
  defaultContainerWidth,
  draggingHopIdx,
  isDragging,
  isPaletteDragging = false,
  disableSlotDroppables = false,
  dropSlot,
  dropCardIdx,
  creatingTransitNodeId = null,
  suppressInitialErrors = false,
  onAddHop,
  onHopChange,
  onMoveLeft,
  onMoveRight,
  onRemoveHop,
  onCreateCompatibleTransit,
  onZoomScaleChange,
  onClearProbe,
  canMutate = true,
}: ChainCanvasProps) {
  const { t } = useI18n();
  const [uuidsExpanded, setUuidsExpanded] = useState(false);
  const isMobileViewport = useMediaQuery('(max-width: 767px)');

  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const hopKeys = useMemo(() => draft.hops.map((h) => h.clientKey), [draft.hops]);

  const naturalWidth = computeNaturalCanvasWidth(draft.hops.length);
  const entryPortInfo = resolveChainEntryPort({
    entryPort: draft.entryPort,
    hops: draft.hops,
    nodesById,
    clientInboundTag: draft.clientInboundTag,
  });
  const entryDisplay = `:${entryPortInfo.port}`;
  const entryTooltip = entryPortInfo.isDefault
    ? t('chains.entryPortDefaultTooltip', { port: String(entryPortInfo.port) })
    : t('chains.entryPortCustomTooltip', { port: String(entryPortInfo.port) });
  const hopQuotaLabel = `${draft.hops.length} / ${MAX_CHAIN_HOPS}`;

  const edgeLabels = useMemo(
    () => ({
      probing: t('chains.probingStatus'),
      skippedRelay: t('chains.edgeSkippedRelay'),
      skippedFail: t('chains.inlineProbeSkippedFail'),
      failedShort: t('chains.probeFailedShort'),
      directOk: t('chains.edgeDirectOk'),
      gatewayOk: t('chains.edgeGatewayOk'),
      dropLabel: t('chains.edgeDropLabel'),
      privateOverlay: t('chains.transitPrivateShort'),
      unitMs: t('common.unitMs'),
    }),
    [t],
  );

  const edgeViews = useMemo(
    () =>
      Array.from({ length: draft.hops.length + 1 }, (_, edgeIndex) =>
        resolveCanvasEdgeView({
          edgeIndex,
          hops: draft.hops,
          egressMode: draft.egressMode,
          probeResult,
          probing,
          labels: edgeLabels,
        }),
      ),
    [draft.hops, draft.egressMode, probeResult, probing, edgeLabels],
  );

  const egressNodeState = resolveCanvasEgressNodeState({
    egressMode: draft.egressMode,
    probeResult,
    probing,
  });

  const egressLabel =
    draft.egressMode === 'blackhole'
      ? t('chains.egressBlackholeFull')
      : draft.egressMode === 'gateway'
        ? draft.gatewayId !== null && gatewaysById.has(draft.gatewayId)
          ? gatewaysById.get(draft.gatewayId)!.name
          : t('chains.egressGatewayFull')
        : t('chains.egressDirectFull');

  const egressIp = !probing ? probeResult?.gateway_probe?.egress_ip : '';
  const transitUuidHops = draft.hops
    .map((hop, idx) => ({ hop, idx }))
    .filter(({ hop, idx }) => idx > 0 && hop.kind === 'node');

  return (
    <section
      aria-label={t('chains.canvasTitle')}
      data-testid="chain-canvas-section"
      className="waygate-card flex min-w-0 flex-col gap-3.5 rounded-lg border border-line-hairline bg-surface p-4"
    >
      {/* Canvas Header */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-0.5">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="type-heading-display text-fg">{t('chains.canvasTitle')}</h2>
            <Pill size="sm" className="mono border-line-hairline bg-input text-fg-secondary">
              {hopQuotaLabel}
            </Pill>
          </div>
          <p className="type-meta text-fg-secondary">
            {isMobileViewport ? t('chains.canvasSubtitleMobile') : t('chains.canvasSubtitle')}
          </p>
        </div>

        {canMutate ? (
          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            disabled={draft.hops.length >= MAX_CHAIN_HOPS}
            onClick={onAddHop}
          >
            {t('chains.addHop')}
          </Button>
        ) : null}
      </div>

      {/* Responsive Mobile Vertical Hop List (< 768px) or Zoomable Desktop Canvas */}
      {isMobileViewport ? (
        <ChainMobileHopList
          draft={draft}
          analysis={analysis}
          nodes={nodes}
          gateways={gateways}
          probeResult={probeResult}
          probing={probing}
          entryDisplay={entryDisplay}
          entryTooltip={entryTooltip}
          entryIsDefault={entryPortInfo.isDefault}
          edgeViews={edgeViews}
          egressNodeState={egressNodeState}
          egressLabel={egressLabel}
          egressIp={egressIp}
          creatingTransitNodeId={creatingTransitNodeId}
          canMutate={canMutate}
          onHopChange={onHopChange}
          onMoveLeft={onMoveLeft}
          onMoveRight={onMoveRight}
          onRemoveHop={onRemoveHop}
          onCreateCompatibleTransit={canMutate ? onCreateCompatibleTransit : undefined}
        />
      ) : (
        <ZoomableCanvasViewport
          naturalWidth={naturalWidth}
          minAutoFitScale={CANVAS_MIN_SCALE}
          defaultContainerWidth={defaultContainerWidth}
          enableCanvasDropzone={isPaletteDragging}
          onScaleChange={onZoomScaleChange}
        >
          <div
            className="flex items-center"
            style={{
              paddingLeft: CANVAS_PADDING_X,
              paddingRight: CANVAS_PADDING_X,
            }}
          >
            {/* Clients Entry Pill */}
            <div
              data-testid="canvas-entry-node"
              title={entryTooltip}
              style={{ width: CANVAS_ENTRY_WIDTH }}
              className="flex shrink-0 flex-col items-center justify-center gap-1 rounded-md border border-line-rim bg-capsule px-3 py-3 text-center"
            >
              <span className="type-header text-[0.625rem] text-fg-muted">{t('chains.entryHopBadge')}</span>
              <span translate="no" className="type-mono-sm font-semibold text-fg">
                {t('chains.clientsEntry', { port: entryDisplay })}
              </span>
              {entryPortInfo.isDefault ? (
                <span className="type-meta text-fg-muted">{` (${t('chains.entryPortDefaultTag')})`}</span>
              ) : null}
            </div>

            {/* Alternating Connector/Drop-Slot & Sortable Hop Cards */}
            <SortableContext items={hopKeys} strategy={horizontalListSortingStrategy}>
              {draft.hops.map((hop, idx) => {
                const edgeView = edgeViews[idx]!;
                const hopProbeState = resolveCanvasHopProbeState({
                  hopIndex: idx,
                  probeResult,
                  probing,
                });
                const slotDropState = dropSlot && dropSlot.index === idx ? dropSlot.state : 'none';
                const cardDropState =
                  dropCardIdx && dropCardIdx.index === idx && draggingHopIdx !== idx
                    ? dropCardIdx.state
                    : 'none';

                return (
                  <Fragment key={hop.clientKey}>
                    <CanvasConnectorEdge
                      edgeView={edgeView}
                      slotIndex={idx}
                      isDragging={isDragging}
                      disableDrop={disableSlotDroppables}
                      dropState={slotDropState}
                    />

                    <CanvasHopNode
                      hop={hop}
                      index={idx}
                      totalHops={draft.hops.length}
                      draft={draft}
                      role={analysis.hopRoles[idx] ?? 'egress'}
                      nodes={nodes}
                      gateways={gateways}
                      issues={analysis.issues}
                      probeState={hopProbeState}
                      isDragging={draggingHopIdx === idx}
                      dropState={cardDropState}
                      creatingTransitNodeId={creatingTransitNodeId}
                      canMutate={canMutate}
                      onChange={onHopChange}
                      onMoveLeft={onMoveLeft}
                      onMoveRight={onMoveRight}
                      onRemove={onRemoveHop}
                      onCreateCompatibleTransit={canMutate ? onCreateCompatibleTransit : undefined}
                    />
                  </Fragment>
                );
              })}
            </SortableContext>

            {/* Final Connector (Egress Link + Append Drop Slot) */}
            <CanvasConnectorEdge
              edgeView={edgeViews[draft.hops.length]!}
              slotIndex={draft.hops.length}
              isAppendSlot
              isDragging={isDragging}
              disableDrop={disableSlotDroppables}
              dropState={dropSlot && dropSlot.index === draft.hops.length ? dropSlot.state : 'none'}
            />

            {/* Egress Node */}
            <div
              data-testid="canvas-egress-node"
              data-probe-state={stateToDataAttr(egressNodeState)}
              style={{ width: CANVAS_EGRESS_WIDTH }}
              className={cn(
                'flex shrink-0 flex-col items-center justify-center gap-1 rounded-md border px-3 py-3 text-center transition-[border-color,background-color] duration-150',
                draft.egressMode === 'blackhole'
                  ? 'border-line-rim bg-muted-tint text-fg-secondary'
                  : egressNodeState === 'fail'
                    ? 'border-crit bg-crit-tint text-crit'
                    : egressNodeState === 'degraded'
                      ? 'border-warn/50 bg-warn-tint text-warn'
                      : egressNodeState === 'skipped-fail'
                        ? 'border-line-hairline bg-capsule text-fg-muted opacity-75'
                        : 'border-ok/45 bg-ok-tint text-ok',
              )}
            >
              <div className="flex items-center gap-1.5">
                {draft.egressMode === 'blackhole' ? (
                  <EgressBlackhole size={14} className="shrink-0" />
                ) : egressNodeState === 'fail' ? (
                  <StatusCrit size={14} className="shrink-0" />
                ) : draft.egressMode === 'gateway' ? (
                  <GatewayHex size={14} className="shrink-0" />
                ) : (
                  <StatusOk size={14} className="shrink-0" />
                )}
                <span translate="no" className="type-table truncate font-semibold">
                  {egressLabel}
                </span>
              </div>
              {egressIp ? (
                <span translate="no" className="type-mono-sm truncate text-[0.6875rem] text-fg-secondary">
                  {egressIp}
                </span>
              ) : (
                <span className="type-meta text-[0.6875rem] opacity-80">
                  {draft.egressMode === 'blackhole'
                    ? t('chains.egressDropRole')
                    : draft.egressMode === 'gateway'
                      ? t('chains.egressGatewayFull')
                      : t('chains.egressRole')}
                </span>
              )}
            </div>
          </div>
        </ZoomableCanvasViewport>
      )}

      {/* Collapsible Advanced Transit UUIDs */}
      {transitUuidHops.length > 0 ? (
        <div className="rounded-md border border-line-divider bg-input/60 px-3 py-2">
          <button
            type="button"
            aria-expanded={uuidsExpanded}
            onClick={() => setUuidsExpanded((prev) => !prev)}
            className="waygate-touch-target flex w-full items-center justify-between gap-2 text-left"
          >
            <span className="type-meta font-medium text-fg-secondary">
              {t('chains.advancedUuidsToggle', { count: transitUuidHops.length })}
            </span>
            <Chevron direction={uuidsExpanded ? 'up' : 'down'} size={13} className="text-fg-muted" />
          </button>

          {uuidsExpanded ? (
            <div className="mt-2.5 flex flex-col gap-2 border-t border-line-divider pt-2.5">
              <p className="type-meta text-fg-muted">{t('chains.advancedUuidsHint')}</p>
              <div className="grid grid-cols-1 gap-2.5 xl:grid-cols-2">
                {transitUuidHops.map(({ hop, idx }) => {
                  const hopLabel = t('chains.hopBadge', { index: idx });
                  const targetName =
                    hop.nodeId !== null ? (nodesById.get(hop.nodeId)?.name ?? hopLabel) : hopLabel;
                  return (
                    <div key={`uuid-${hop.clientKey}`} className="flex flex-col gap-1">
                      <label htmlFor={`hop-uuid-${idx}`} className="type-mono-sm text-fg-secondary">
                        {hopLabel} · {targetName}
                      </label>
                      <TextInput
                        id={`hop-uuid-${idx}`}
                        monospace
                        disabled={!canMutate}
                        value={hop.transitUuid}
                        placeholder={t('chains.transitUuidAutoPlaceholder')}
                        onChange={(e) =>
                          onHopChange(idx, {
                            ...hop,
                            transitUuid: e.target.value,
                          })
                        }
                      />
                    </div>
                  );
                })}
              </div>
            </div>
          ) : null}
        </div>
      ) : null}

      {/* Inline Probe Summary & Legend (existing chain) */}
      {chain ? (
        <ChainInlineProbeBar
          chain={chain}
          probing={probing}
          probeResult={probeResult}
          onClearProbe={onClearProbe}
        />
      ) : null}

      {/* Plain-Language Graph Validation Banner */}
      {!(suppressInitialErrors && analysis.hasErrors) &&
      !(
        analysis.hasErrors &&
        analysis.summaryDescriptor.kind === 'error' &&
        analysis.summaryDescriptor.issue?.hopIndex !== undefined
      ) ? (
        <InlineAlertBanner
          severity={analysis.hasErrors ? 'error' : draft.enabled ? 'success' : 'info'}
          message={formatLocalizedGraphSummary(analysis, t)}
        />
      ) : null}
    </section>
  );
}

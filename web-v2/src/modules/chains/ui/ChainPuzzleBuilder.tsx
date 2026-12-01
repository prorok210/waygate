import { Fragment, useMemo } from 'react';
import type { DragEvent } from 'react';
import type { ChainHopKind, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Button, Plus } from '@/common/ui';
import { useI18n } from '@/i18n';
import type { ChainDraft, ChainHopDraft, GraphAnalysis, PuzzleDragPayload } from '../model/chainDraft';
import { MAX_CHAIN_HOPS } from '../model/chainDraft';
import { HopBuilderRow } from './HopBuilderRow';
import { ResourceCatalogPanel } from './ResourceCatalogPanel';

export interface ChainPuzzleBuilderProps {
  draft: ChainDraft;
  analysis: GraphAnalysis;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  draggingHopIdx: number | null;
  dropIndicator: { idx: number; state: 'valid' | 'invalid' } | null;
  endDropActive: boolean;
  onAddHop: () => void;
  onInsertCatalogResource: (kind: ChainHopKind, id: number) => void;
  onHopChange: (index: number, next: ChainHopDraft) => void;
  onMoveUp: (index: number) => void;
  onMoveDown: (index: number) => void;
  onRemoveHop: (index: number) => void;
  onStartDrag: (event: DragEvent<HTMLElement>, payload: PuzzleDragPayload) => void;
  onDragOverRow: (index: number, event: DragEvent<HTMLElement>) => void;
  onDropOnRow: (index: number, event: DragEvent<HTMLElement>) => void;
  onDragOverEnd: (event: DragEvent<HTMLElement>) => void;
  onDragLeaveEnd: () => void;
  onDropOnEnd: (event: DragEvent<HTMLElement>) => void;
  onDragEnd: () => void;
}

export function ChainPuzzleBuilder({
  draft,
  analysis,
  nodes,
  gateways,
  draggingHopIdx,
  dropIndicator,
  endDropActive,
  onAddHop,
  onInsertCatalogResource,
  onHopChange,
  onMoveUp,
  onMoveDown,
  onRemoveHop,
  onStartDrag,
  onDragOverRow,
  onDropOnRow,
  onDragOverEnd,
  onDragLeaveEnd,
  onDropOnEnd,
  onDragEnd,
}: ChainPuzzleBuilderProps) {
  const { t } = useI18n();
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);
  const gatewaysById = useMemo(() => new Map(gateways.map((g) => [g.id, g])), [gateways]);

  const entryDisplay = draft.entryPort > 0 ? `:${draft.entryPort}` : ':Auto';
  const egressDisplay =
    draft.egressMode === 'blackhole'
      ? t('chains.egressBlackhole')
      : draft.egressMode === 'gateway'
        ? draft.gatewayId !== null && gatewaysById.has(draft.gatewayId)
          ? `${t('chains.egressGateway')}: ${gatewaysById.get(draft.gatewayId)?.name}`
          : t('chains.egressGateway')
        : t('chains.egressDirect');

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-[260px_minmax(0,1fr)]">
      <ResourceCatalogPanel
        draft={draft}
        nodes={nodes}
        gateways={gateways}
        onInsertResource={onInsertCatalogResource}
        onStartDrag={onStartDrag}
        onEndDrag={onDragEnd}
      />

      <section
        aria-label={t('chains.pipelineTitle', { count: draft.hops.length, max: MAX_CHAIN_HOPS })}
        className="flex flex-col gap-3 rounded-lg border border-line-hairline bg-surface p-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-col gap-0.5">
            <h3 className="type-heading text-fg">
              {t('chains.pipelineTitle', { count: draft.hops.length, max: MAX_CHAIN_HOPS })}
            </h3>
            <p className="type-meta text-fg-secondary">{t('chains.pipelineHint')}</p>
          </div>

          <Button
            variant="secondary"
            size="sm"
            leftIcon={<Plus size={14} />}
            disabled={draft.hops.length >= MAX_CHAIN_HOPS}
            onClick={onAddHop}
          >
            {t('chains.addHop')}
          </Button>
        </div>

        {/* Summary Breadcrumb Ribbon */}
        <div
          aria-label={t('chains.summaryRibbonAria')}
          className="flex flex-wrap items-center gap-1.5 rounded-md border border-line-divider bg-input px-3 py-2"
        >
          <span
            translate="no"
            className="type-mono-sm rounded-full border border-line-rim bg-capsule px-2 py-0.5 text-fg"
          >
            {t('chains.clientsEntry', { port: entryDisplay })}
          </span>
          {draft.hops.map((hop, idx) => {
            const label =
              hop.kind === 'gateway'
                ? hop.gatewayId !== null
                  ? (gatewaysById.get(hop.gatewayId)?.name ?? `#${hop.gatewayId}`)
                  : `#${idx + 1}`
                : hop.nodeId !== null
                  ? (nodesById.get(hop.nodeId)?.name ?? `#${hop.nodeId}`)
                  : `#${idx + 1}`;
            return (
              <Fragment key={`ribbon-${hop.clientKey}`}>
                <span aria-hidden="true" className="text-fg-muted">
                  ▸
                </span>
                <span
                  translate="no"
                  className={cn(
                    'type-mono-sm rounded-full border px-2 py-0.5',
                    hop.kind === 'gateway'
                      ? 'border-series-orchid/35 bg-orchid-tint text-series-orchid'
                      : analysis.hopRoles[idx] === 'client_termination'
                        ? 'border-series-teal/35 bg-teal-tint text-series-teal'
                        : 'border-line-hairline bg-capsule text-fg-secondary',
                  )}
                >
                  {label}
                </span>
              </Fragment>
            );
          })}
          <span aria-hidden="true" className="text-fg-muted">
            ▸
          </span>
          <span
            translate="no"
            className={cn(
              'type-mono-sm rounded-full border px-2 py-0.5',
              draft.egressMode === 'blackhole'
                ? 'border-line-rim bg-muted-tint text-fg-secondary'
                : 'border-ok/35 bg-ok-tint text-ok',
            )}
          >
            {egressDisplay}
          </span>
        </div>

        {/* Ordered Hop Rows */}
        <div className="flex flex-col gap-2.5">
          {draft.hops.map((hop, idx) => (
            <HopBuilderRow
              key={hop.clientKey}
              hop={hop}
              index={idx}
              totalHops={draft.hops.length}
              draft={draft}
              role={analysis.hopRoles[idx] ?? 'egress'}
              nodes={nodes}
              gateways={gateways}
              issues={analysis.issues}
              isDragging={draggingHopIdx === idx}
              dropState={
                dropIndicator && dropIndicator.idx === idx && draggingHopIdx !== idx
                  ? dropIndicator.state
                  : 'none'
              }
              onChange={onHopChange}
              onMoveUp={onMoveUp}
              onMoveDown={onMoveDown}
              onRemove={onRemoveHop}
              onStartDrag={onStartDrag}
              onDragOver={onDragOverRow}
              onDrop={onDropOnRow}
              onDragEnd={onDragEnd}
            />
          ))}
        </div>

        {/* Append Drop Zone */}
        <div
          data-testid="puzzle-append-dropzone"
          onDragOver={onDragOverEnd}
          onDragLeave={onDragLeaveEnd}
          onDrop={onDropOnEnd}
          className={cn(
            'type-meta flex items-center justify-center rounded-md border border-dashed px-3 py-2.5 text-center transition-[border-color,background-color,color] duration-150',
            endDropActive
              ? 'border-accent-signal bg-accent-tint text-fg'
              : 'border-line-hairline bg-input/60 text-fg-muted',
          )}
        >
          {t('chains.dropToAppendHint')}
        </div>
      </section>
    </div>
  );
}

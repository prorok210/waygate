import { useCallback, useMemo } from 'react';
import type { KeyboardEvent, MouseEvent } from 'react';
import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import type { Schemas } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, CloseIcon, Pill, Select, StatusCrit } from '@/common/ui';
import { useI18n } from '@/i18n';
import { useCanvasScale } from '../hooks/useCanvasScale';
import { CANVAS_HOP_WIDTH } from '../model/canvasLayout';
import type { ChainDraft, ChainHopDraft, ChainHopRole, GraphValidationIssue } from '../model/chainDraft';
import { getNodeCoreType, isHAProxySourceHop, isWg0ForbiddenAt } from '../model/chainDraft';
import { formatHopMetadataLine } from '../model/chainEntryPort';
import { type ChainDragItemData, scaleSortableTransform } from '../model/dragHelpers';
import { formatLocalizedChainIssue } from '../model/graphSummary';
import { getHopGatewayOptions, getHopNodeOptions } from '../model/graphValidation';
import { buildHopAfterKindChange } from '../model/hopOptions';
import { type InlineProbeState, stateToDataAttr } from '../model/probeStates';
import { getHopTransitInboundControlState } from '../model/hopTransitInboundControl';
import { getNodeTransitInbounds } from '../model/transitInboundValidation';
import { CanvasHopPoolFields } from './CanvasHopPoolFields';
import { CanvasHopTargetSelect } from './CanvasHopTargetSelect';
import { CanvasHopTransitInboundSelect } from './CanvasHopTransitInboundSelect';

export interface CanvasHopNodeProps {
  hop: ChainHopDraft;
  index: number;
  totalHops: number;
  draft: ChainDraft;
  role: ChainHopRole;
  nodes: Schemas['NodeDTO'][];
  gateways: Schemas['GatewayDTO'][];
  issues: GraphValidationIssue[];
  probeState: InlineProbeState;
  isDragging: boolean;
  dropState: 'none' | 'valid' | 'invalid';
  creatingTransitNodeId?: number | null;
  onChange: (index: number, next: ChainHopDraft) => void;
  onMoveLeft: (index: number) => void;
  onMoveRight: (index: number) => void;
  onRemove: (index: number) => void;
  onCreateCompatibleTransit?: (nodeId: number) => void;
  canMutate?: boolean;
}

export function CanvasHopNode({
  hop,
  index,
  totalHops,
  draft,
  role,
  nodes,
  gateways,
  issues,
  probeState,
  isDragging,
  dropState,
  creatingTransitNodeId = null,
  onChange,
  onMoveLeft,
  onMoveRight,
  onRemove,
  onCreateCompatibleTransit,
  canMutate = true,
}: CanvasHopNodeProps) {
  const { t } = useI18n();
  const canvasScale = useCanvasScale();

  const {
    active,
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging: isSortableDragging,
  } = useSortable({
    id: hop.clientKey,
    disabled: !canMutate,
    data: {
      source: 'track',
      type: 'hop',
      hopKey: hop.clientKey,
      index,
    } satisfies ChainDragItemData,
    attributes: {
      role: 'group',
      roleDescription: 'sortable',
    },
  });

  const setCardRef = useCallback(
    (node: HTMLDivElement | null) => {
      setNodeRef(node);
      setActivatorNodeRef(node);
    },
    [setActivatorNodeRef, setNodeRef],
  );

  const pointerListeners = useMemo(() => {
    if (!listeners) return undefined;
    const { onKeyDown: _ignored, ...rest } = listeners;
    return rest;
  }, [listeners]);

  const dragging = isDragging || isSortableDragging;
  const scaledTransform = scaleSortableTransform(transform, canvasScale);

  const isTerminating = role === 'client_termination';
  const isBlackhole = draft.egressMode === 'blackhole' && index === totalHops - 1;
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);

  const nodeOptions = getHopNodeOptions(index, draft, nodes, {
    unconfiguredCoreReason: t('chains.nodeCoreNotConfiguredHint'),
  });
  const gatewayOptions = getHopGatewayOptions(index, draft, gateways);

  const selectedNode = hop.kind === 'node' && hop.nodeId !== null ? nodesById.get(hop.nodeId) : undefined;
  const selectedGateway =
    hop.kind === 'gateway' && hop.gatewayId !== null
      ? gateways.find((g) => g.id === hop.gatewayId)
      : undefined;

  const coreType = getNodeCoreType(selectedNode);
  const hopIssues = issues.filter((issue) => issue.hopIndex === index);
  const wg0BlockedByGateway = isWg0ForbiddenAt(draft.hops, index);
  const recommendIpv6 = hop.kind === 'node' && isHAProxySourceHop(draft.hops, index, nodesById);
  const prevHop = index > 0 ? draft.hops[index - 1] : undefined;
  const prevNode =
    prevHop?.kind === 'node' && prevHop.nodeId !== null ? nodesById.get(prevHop.nodeId) : undefined;
  const transitInbounds = getNodeTransitInbounds(selectedNode);
  const {
    effective: effectiveTransit,
    showSelect: showTransitInboundSelect,
    showFallbackSelect,
    showCreateAction: showCreateCompatibleAction,
    effectivePrimaryTag,
  } = getHopTransitInboundControlState({
    index,
    isTerminating,
    hopKind: hop.kind,
    transitFamily: hop.transitFamily,
    transitInboundTag: hop.transitInboundTag,
    fallbackTransitInboundTag: hop.fallbackTransitInboundTag,
    transitInboundsCount: transitInbounds.length,
    prevNode,
    selectedNode,
    hasCreateHandler: Boolean(onCreateCompatibleTransit),
  });

  const roleLabel =
    role === 'client_termination'
      ? t('chains.clientTermination')
      : role === 'entry_relay'
        ? t('chains.entryRelay')
        : isBlackhole
          ? t('chains.egressDropRole')
          : t('chains.egressRole');

  const handleKindChange = (nextKind: Schemas['ChainHopKind']) => {
    if (index === 0 || nextKind === hop.kind) return;
    onChange(index, buildHopAfterKindChange(hop, nextKind, nodeOptions, gatewayOptions));
  };

  const handleCardKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!canMutate || event.target !== event.currentTarget) return;
    listeners?.onKeyDown?.(event);
    if (event.defaultPrevented || active !== null) return;
    if (event.key === 'ArrowLeft' && index > 0) {
      event.preventDefault();
      onMoveLeft(index);
    } else if (event.key === 'ArrowRight' && index < totalHops - 1) {
      event.preventDefault();
      onMoveRight(index);
    }
  };

  const stopControlPropagation = (event: MouseEvent) => {
    event.stopPropagation();
  };

  const metadataLine = formatHopMetadataLine({
    selectedNode,
    selectedGateway,
    hopIndex: index,
    entryPort: draft.entryPort,
    role,
    clientInboundTag: draft.clientInboundTag,
    transitInboundTag: hop.transitInboundTag,
    prevNode,
    transitFamily: hop.transitFamily,
  });

  const cardBorderClass = dragging
    ? 'border-dashed border-accent-signal/60 bg-accent-tint/20 opacity-45'
    : dropState === 'invalid'
      ? 'border-dashed border-crit bg-crit-tint/70'
      : dropState === 'valid'
        ? 'border-dashed border-accent-signal bg-accent-tint'
        : probeState === 'fail'
          ? 'border-crit bg-crit-tint/25'
          : hopIssues.length > 0
            ? 'border-crit/70'
            : probeState === 'ok'
              ? 'border-ok/45'
              : probeState === 'degraded'
                ? 'border-warn/45'
                : probeState === 'skipped-fail'
                  ? 'border-line-hairline opacity-75'
                  : 'border-line-hairline hover:border-line-rim';

  return (
    <div
      ref={setCardRef}
      {...attributes}
      {...pointerListeners}
      data-testid={`canvas-hop-node-${index}`}
      data-role={role}
      data-terminating={isTerminating ? 'true' : 'false'}
      data-probe-state={stateToDataAttr(probeState)}
      data-drop-state={dropState}
      data-dragging={dragging ? 'true' : 'false'}
      aria-label={t('chains.dragHopCardAria', { index })}
      onKeyDown={handleCardKeyDown}
      style={{
        width: CANVAS_HOP_WIDTH,
        transform: CSS.Transform.toString(scaledTransform),
        transition,
      }}
      className={cn(
        'waygate-capsule relative flex shrink-0 flex-col gap-2.5 overflow-hidden rounded-md border bg-capsule p-3 transition-[border-color,background-color,opacity] duration-150 ease-out',
        canMutate ? 'cursor-grab active:cursor-grabbing' : 'cursor-default',
        cardBorderClass,
      )}
    >
      {isTerminating ? (
        <span
          aria-hidden="true"
          data-testid="terminating-top-accent"
          className="absolute inset-x-0 top-0 h-[2px] bg-series-teal"
        />
      ) : null}

      <div className="flex flex-col gap-1.5">
        <div className="flex items-center justify-between gap-1.5">
          <span
            className={cn(
              'type-mono-sm shrink-0 font-semibold',
              isTerminating ? 'text-accent-signal' : 'text-fg',
            )}
          >
            {t('chains.hopBadge', { index })}
          </span>

          <div className="flex shrink-0 items-center gap-1" onClick={stopControlPropagation}>
            <button
              type="button"
              disabled={!canMutate || index === 0}
              aria-label={t('chains.moveHopLeftAria', { index })}
              onClick={() => onMoveLeft(index)}
              className="waygate-touch-target grid size-8 place-items-center rounded-sm border border-line-control bg-elevated text-fg transition-colors hover:border-line-rim hover:bg-elevated/80 disabled:cursor-not-allowed disabled:border-line-hairline disabled:text-fg-secondary disabled:opacity-40"
            >
              <Chevron direction="left" size={14} />
            </button>
            <button
              type="button"
              disabled={!canMutate || index === totalHops - 1}
              aria-label={t('chains.moveHopRightAria', { index })}
              onClick={() => onMoveRight(index)}
              className="waygate-touch-target grid size-8 place-items-center rounded-sm border border-line-control bg-elevated text-fg transition-colors hover:border-line-rim hover:bg-elevated/80 disabled:cursor-not-allowed disabled:border-line-hairline disabled:text-fg-secondary disabled:opacity-40"
            >
              <Chevron direction="right" size={14} />
            </button>
            <button
              type="button"
              disabled={!canMutate || totalHops <= 1}
              aria-label={t('chains.removeHopAria', { index })}
              onClick={() => onRemove(index)}
              className="waygate-touch-target grid size-8 place-items-center rounded-sm border border-line-control bg-elevated text-fg transition-colors hover:border-crit/60 hover:bg-crit-tint hover:text-crit disabled:cursor-not-allowed disabled:border-line-hairline disabled:text-fg-secondary disabled:opacity-40"
            >
              <CloseIcon size={13} />
            </button>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Pill
            size="xs"
            data-testid={`canvas-hop-role-${index}`}
            icon={
              isTerminating ? (
                <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" />
              ) : undefined
            }
            className={cn(
              'w-fit max-w-full gap-1 border-transparent',
              isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary',
            )}
          >
            {roleLabel}
          </Pill>
          {isTerminating && draft.clientInboundTag.trim() !== '' ? (
            <Pill
              size="xs"
              translate="no"
              data-testid={`canvas-hop-inbound-${index}`}
              title={draft.clientInboundTag.trim()}
              className="mono max-w-[120px] truncate border-line-hairline bg-input text-fg-secondary"
            >
              {draft.clientInboundTag.trim()}
            </Pill>
          ) : null}
        </div>
      </div>

      <CanvasHopTargetSelect
        canMutate={canMutate}
        hop={hop}
        index={index}
        isBlackhole={isBlackhole}
        coreType={coreType}
        hasError={hopIssues.length > 0}
        nodeOptions={nodeOptions}
        gatewayOptions={gatewayOptions}
        onKindChange={handleKindChange}
        onSelectNode={(nodeId) =>
          onChange(index, { ...hop, nodeId, transitInboundTag: '', fallbackTransitInboundTag: '' })
        }
        onSelectGateway={(gatewayId) =>
          onChange(index, { ...hop, gatewayId, transitInboundTag: '', fallbackTransitInboundTag: '' })
        }
      />

      <span
        translate="no"
        title={metadataLine}
        className="type-mono-sm truncate text-[0.6875rem] text-fg-muted"
      >
        {metadataLine}
      </span>

      <div className="flex items-center justify-between gap-2 border-t border-line-divider pt-2">
        <span className="type-meta shrink-0 text-[0.6875rem] text-fg-secondary">
          {t('chains.transitLabel')}
        </span>

        {index === 0 ? (
          <Pill size="xs" className="mono border-line-hairline bg-input text-fg-muted">
            {t('chains.entryHopBadge')}
          </Pill>
        ) : hop.kind === 'gateway' ? (
          <Pill size="xs" translate="no" className="mono border-line-hairline bg-input text-fg-muted">
            auto
          </Pill>
        ) : (
          <div className="min-w-0 flex-1 max-w-[168px]">
            <Select
              id={`hop-transit-${index}`}
              size="sm"
              disabled={!canMutate}
              ariaLabel={`${t('chains.transitLabel')} ${t('chains.hopBadge', { index })}`}
              value={hop.transitFamily}
              onValueChange={(nextVal) =>
                onChange(index, {
                  ...hop,
                  transitFamily: nextVal as Schemas['ChainHopTransitFamily'],
                  transitInboundTag: nextVal === 'wg0' ? '' : hop.transitInboundTag,
                  fallbackTransitInboundTag: nextVal === 'wg0' ? '' : hop.fallbackTransitInboundTag,
                })
              }
            >
              <option value="ipv4">ipv4</option>
              <option value="ipv6">ipv6</option>
              <option value="ipv6_prefer">ipv6_prefer</option>
              <option value="ipv4_prefer">ipv4_prefer</option>
              <option value="wg0" disabled={wg0BlockedByGateway}>
                {wg0BlockedByGateway ? t('chains.wg0UnavailableOption') : t('chains.transitPrivateOverlay')}
              </option>
            </Select>
          </div>
        )}
      </div>

      {showTransitInboundSelect ? (
        <CanvasHopTransitInboundSelect
          canMutate={canMutate}
          index={index}
          value={hop.transitInboundTag}
          fallbackValue={hop.fallbackTransitInboundTag}
          transitInbounds={transitInbounds}
          resolvedInbound={effectiveTransit.descriptor}
          isAutoFallback={effectiveTransit.isAutoFallback}
          prevCoreType={prevNode ? getNodeCoreType(prevNode) : undefined}
          showFallbackSelect={showFallbackSelect}
          effectivePrimaryTag={effectivePrimaryTag}
          showCreateCompatibleAction={showCreateCompatibleAction}
          creatingCompatible={selectedNode !== undefined && creatingTransitNodeId === selectedNode.id}
          onChange={(nextTag) =>
            onChange(index, {
              ...hop,
              transitInboundTag: nextTag,
              fallbackTransitInboundTag:
                nextTag !== '' && nextTag === hop.fallbackTransitInboundTag
                  ? ''
                  : hop.fallbackTransitInboundTag,
            })
          }
          onFallbackChange={(nextTag) => onChange(index, { ...hop, fallbackTransitInboundTag: nextTag })}
          onCreateCompatible={
            selectedNode && onCreateCompatibleTransit
              ? () => onCreateCompatibleTransit(selectedNode.id)
              : undefined
          }
        />
      ) : null}

      <CanvasHopPoolFields index={index} hop={hop} canMutate={canMutate} onChange={onChange} />

      {recommendIpv6 ? (
        <Pill size="xs" className="w-fit border-info/35 bg-info-tint text-info">
          {t('chains.recommendedIpv6Badge')}
        </Pill>
      ) : null}

      {probeState === 'fail' ? (
        <div
          data-testid={`canvas-hop-probe-fail-${index}`}
          className="inline-flex items-center gap-1 rounded-sm border border-crit/45 bg-crit-tint px-2 py-1 text-[0.6875rem] font-medium text-crit"
        >
          <StatusCrit size={12} className="shrink-0" />
          <span>{t('chains.probeStatusFailed')}</span>
        </div>
      ) : null}

      {hopIssues.length > 0 ? (
        <div className="flex flex-col gap-0.5" role="alert">
          {hopIssues.map((issue, idx) => (
            <p key={idx} className="type-meta text-[0.6875rem] leading-snug text-crit">
              {formatLocalizedChainIssue(issue, t) ?? issue.message}
            </p>
          ))}
        </div>
      ) : null}
    </div>
  );
}

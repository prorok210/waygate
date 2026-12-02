import { useMemo } from 'react';
import type { DragEvent, KeyboardEvent, MouseEvent } from 'react';
import type { ChainHopKind, ChainHopTransitFamily, GatewayDTO, NodeDTO } from '@/api/types';
import { cn } from '@/common/cn';
import { Chevron, CloseIcon, Select, StatusCrit } from '@/common/ui';
import { useI18n } from '@/i18n';
import { CANVAS_HOP_WIDTH } from '../model/canvasLayout';
import type {
  ChainDraft,
  ChainHopDraft,
  ChainHopRole,
  GraphValidationIssue,
  PuzzleDragPayload,
} from '../model/chainDraft';
import { getNodeCoreType, isHAProxySourceHop, isWg0ForbiddenAt } from '../model/chainDraft';
import { getHopGatewayOptions, getHopNodeOptions } from '../model/graphValidation';
import { type InlineProbeState, stateToDataAttr } from '../model/probeStates';
import { CanvasHopTargetSelect } from './CanvasHopTargetSelect';

const INTERACTIVE_CHILD_SELECTOR = 'button, input, textarea, select, [role="combobox"], [role="option"]';

export interface CanvasHopNodeProps {
  hop: ChainHopDraft;
  index: number;
  totalHops: number;
  draft: ChainDraft;
  role: ChainHopRole;
  nodes: NodeDTO[];
  gateways: GatewayDTO[];
  issues: GraphValidationIssue[];
  probeState: InlineProbeState;
  isDragging: boolean;
  dropState: 'none' | 'valid' | 'invalid';
  onChange: (index: number, next: ChainHopDraft) => void;
  onMoveLeft: (index: number) => void;
  onMoveRight: (index: number) => void;
  onRemove: (index: number) => void;
  onStartDrag: (event: DragEvent<HTMLElement>, payload: PuzzleDragPayload) => void;
  onDragOverCard: (index: number, event: DragEvent<HTMLElement>) => void;
  onDropOnCard: (index: number, event: DragEvent<HTMLElement>) => void;
  onDragEnd: () => void;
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
  onChange,
  onMoveLeft,
  onMoveRight,
  onRemove,
  onStartDrag,
  onDragOverCard,
  onDropOnCard,
  onDragEnd,
}: CanvasHopNodeProps) {
  const { t } = useI18n();
  const isTerminating = role === 'client_termination';
  const isBlackhole = draft.egressMode === 'blackhole' && index === totalHops - 1;
  const nodesById = useMemo(() => new Map(nodes.map((n) => [n.id, n])), [nodes]);

  const nodeOptions = getHopNodeOptions(index, draft, nodes);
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

  const roleLabel =
    role === 'client_termination'
      ? t('chains.clientTermination')
      : role === 'entry_relay'
        ? t('chains.entryRelay')
        : isBlackhole
          ? t('chains.egressDropRole')
          : t('chains.egressRole');

  const handleKindChange = (nextKind: ChainHopKind) => {
    if (index === 0 || nextKind === hop.kind) return;
    if (nextKind === 'gateway') {
      const firstGw = gatewayOptions.find((o) => !o.disabled)?.item ?? null;
      onChange(index, {
        ...hop,
        kind: 'gateway',
        nodeId: null,
        gatewayId: firstGw ? firstGw.id : null,
        transitFamily: 'auto',
        transitUuid: '',
      });
    } else {
      const firstNode = nodeOptions.find((o) => !o.disabled)?.item ?? null;
      onChange(index, {
        ...hop,
        kind: 'node',
        nodeId: firstNode ? firstNode.id : null,
        gatewayId: null,
        transitFamily: 'ipv4',
        transitUuid: '',
      });
    }
  };

  const handleCardDragStart = (event: DragEvent<HTMLDivElement>) => {
    const target = event.target as HTMLElement | null;
    if (target && target !== event.currentTarget && target.closest(INTERACTIVE_CHILD_SELECTOR)) {
      event.preventDefault();
      return;
    }
    onStartDrag(event, { source: 'track', index });
  };

  const handleCardKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget) return;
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

  const metadataLine = selectedNode
    ? `${coreType} · :${
        coreType === 'haproxy'
          ? draft.entryPort > 0
            ? draft.entryPort
            : 443
          : index === 0
            ? selectedNode.direct_port || 443
            : selectedNode.transit_port || 8444
      } · ${selectedNode.public_ipv4 || selectedNode.public_ipv6 || selectedNode.wg_ip || '—'}`
    : selectedGateway
      ? `${selectedGateway.protocol} · :${selectedGateway.summary?.port ?? 443} · ${
          selectedGateway.summary?.host ?? '—'
        }`
      : '—';

  const cardBorderClass = isDragging
    ? 'scale-[1.02] border-accent-signal bg-elevated opacity-90 shadow-overlay'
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
      data-testid={`canvas-hop-node-${index}`}
      data-role={role}
      data-terminating={isTerminating ? 'true' : 'false'}
      data-probe-state={stateToDataAttr(probeState)}
      data-drop-state={dropState}
      draggable
      tabIndex={0}
      aria-label={t('chains.dragHopCardAria', { index })}
      onDragStart={handleCardDragStart}
      onDragOver={(e) => onDragOverCard(index, e)}
      onDrop={(e) => onDropOnCard(index, e)}
      onDragEnd={onDragEnd}
      onKeyDown={handleCardKeyDown}
      style={{ width: CANVAS_HOP_WIDTH }}
      className={cn(
        'waygate-capsule relative flex shrink-0 cursor-grab flex-col gap-2.5 overflow-hidden rounded-md border bg-capsule p-3 transition-[border-color,transform,background-color,opacity] duration-150 ease-out active:cursor-grabbing',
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
            translate="no"
            className={cn(
              'type-mono-sm shrink-0 font-semibold',
              isTerminating ? 'text-accent-signal' : 'text-fg',
            )}
          >
            Hop {index}
          </span>

          <div
            className="flex shrink-0 items-center gap-0.5"
            onMouseDown={stopControlPropagation}
            onClick={stopControlPropagation}
          >
            <button
              type="button"
              disabled={index === 0}
              aria-label={t('chains.moveHopLeftAria', { index })}
              onClick={() => onMoveLeft(index)}
              className="waygate-touch-target grid size-6 place-items-center rounded-sm border border-line-hairline bg-elevated text-fg-secondary transition-colors hover:border-line-rim hover:text-fg disabled:cursor-not-allowed disabled:opacity-35"
            >
              <Chevron direction="left" size={12} />
            </button>
            <button
              type="button"
              disabled={index === totalHops - 1}
              aria-label={t('chains.moveHopRightAria', { index })}
              onClick={() => onMoveRight(index)}
              className="waygate-touch-target grid size-6 place-items-center rounded-sm border border-line-hairline bg-elevated text-fg-secondary transition-colors hover:border-line-rim hover:text-fg disabled:cursor-not-allowed disabled:opacity-35"
            >
              <Chevron direction="right" size={12} />
            </button>
            <button
              type="button"
              disabled={totalHops <= 1}
              aria-label={t('chains.removeHopAria', { index })}
              onClick={() => onRemove(index)}
              className="waygate-touch-target grid size-6 place-items-center rounded-sm border border-line-hairline bg-elevated text-fg-secondary transition-colors hover:border-crit/60 hover:bg-crit-tint hover:text-crit disabled:cursor-not-allowed disabled:opacity-35"
            >
              <CloseIcon size={11} />
            </button>
          </div>
        </div>

        <span
          data-testid={`canvas-hop-role-${index}`}
          className={cn(
            'inline-flex w-fit max-w-full items-center gap-1 rounded-full px-2 py-0.5 text-[0.6875rem] font-medium whitespace-nowrap',
            isTerminating ? 'bg-teal-tint text-series-teal' : 'bg-muted-tint text-fg-secondary',
          )}
        >
          {isTerminating ? (
            <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-series-teal" />
          ) : null}
          <span>{roleLabel}</span>
        </span>
      </div>

      <CanvasHopTargetSelect
        hop={hop}
        index={index}
        isBlackhole={isBlackhole}
        coreType={coreType}
        hasError={hopIssues.length > 0}
        nodeOptions={nodeOptions}
        gatewayOptions={gatewayOptions}
        onKindChange={handleKindChange}
        onSelectNode={(nodeId) => onChange(index, { ...hop, nodeId })}
        onSelectGateway={(gatewayId) => onChange(index, { ...hop, gatewayId })}
      />

      <span
        translate="no"
        title={metadataLine}
        className="type-mono-sm truncate text-[0.6875rem] text-fg-muted"
      >
        {metadataLine}
      </span>

      <div
        className="flex items-center justify-between gap-2 border-t border-line-divider pt-2"
        onMouseDown={stopControlPropagation}
      >
        <span className="type-meta shrink-0 text-[0.6875rem] text-fg-secondary">
          {t('chains.transitLabel')}
        </span>

        {index === 0 ? (
          <span className="type-mono-sm rounded-full border border-line-hairline bg-input px-2 py-0.5 text-[0.6875rem] text-fg-muted">
            {t('chains.entryHopBadge')}
          </span>
        ) : hop.kind === 'gateway' ? (
          <span
            translate="no"
            className="type-mono-sm rounded-full border border-line-hairline bg-input px-2 py-0.5 text-[0.6875rem] text-fg-muted"
          >
            auto
          </span>
        ) : (
          <div className="w-[118px]">
            <Select
              id={`hop-transit-${index}`}
              size="sm"
              ariaLabel={`${t('chains.transitLabel')} Hop ${index}`}
              value={hop.transitFamily}
              onValueChange={(nextVal) =>
                onChange(index, {
                  ...hop,
                  transitFamily: nextVal as ChainHopTransitFamily,
                })
              }
            >
              <option value="ipv4">ipv4</option>
              <option value="ipv6">ipv6</option>
              <option value="wg0" disabled={wg0BlockedByGateway}>
                {wg0BlockedByGateway ? t('chains.wg0UnavailableOption') : 'wg0'}
              </option>
            </Select>
          </div>
        )}
      </div>

      {recommendIpv6 ? (
        <span className="inline-flex w-fit items-center rounded-full border border-info/35 bg-info-tint px-2 py-0.5 text-[0.6875rem] font-medium text-info">
          {t('chains.recommendedIpv6Badge')}
        </span>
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
              {issue.message}
            </p>
          ))}
        </div>
      ) : null}
    </div>
  );
}

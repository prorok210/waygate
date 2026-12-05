import { useDroppable } from '@dnd-kit/core';
import { cn } from '@/common/cn';
import { useReducedMotion } from '@/common/hooks/useReducedMotion';
import { CloseIcon, getPillLabelClass } from '@/common/ui';
import { useI18n } from '@/i18n';
import { CANVAS_EDGE_WIDTH } from '../model/canvasLayout';
import type { CanvasEdgeView } from '../model/canvasProbeView';
import { type ChainDropTargetData, makeDropSlotId } from '../model/dragHelpers';
import { stateToDataAttr } from '../model/probeStates';

export interface CanvasConnectorEdgeProps {
  edgeView: CanvasEdgeView;
  slotIndex: number;
  isAppendSlot?: boolean;
  isDragging: boolean;
  disableDrop?: boolean;
  dropState: 'none' | 'valid' | 'invalid';
}

export function CanvasConnectorEdge({
  edgeView,
  slotIndex,
  isAppendSlot = false,
  isDragging,
  disableDrop = false,
  dropState,
}: CanvasConnectorEdgeProps) {
  const { t } = useI18n();
  const reducedMotion = useReducedMotion();

  const { setNodeRef } = useDroppable({
    id: makeDropSlotId(slotIndex),
    disabled: disableDrop,
    data: { type: 'slot', slotIndex } satisfies ChainDropTargetData,
  });

  const dropLabel =
    dropState === 'invalid'
      ? t('chains.dropSlotInvalid')
      : isAppendSlot
        ? t('chains.dropSlotAppend')
        : t('chains.dropSlotInsert', { index: slotIndex });

  return (
    <div
      ref={setNodeRef}
      data-testid={`canvas-drop-slot-${slotIndex}`}
      data-drop-state={dropState}
      data-probe-hop={edgeView.probeHopAttr}
      data-probe-state={stateToDataAttr(edgeView.state)}
      data-probe-detail={edgeView.state}
      style={{ width: CANVAS_EDGE_WIDTH }}
      className="relative flex shrink-0 flex-col items-center justify-center self-stretch px-1 py-2"
    >
      {isDragging ? (
        <div
          className={cn(
            'flex h-full min-h-[112px] w-full flex-col items-center justify-center rounded-md border-[1.5px] border-dashed px-2 text-center transition-[border-color,background-color,color] duration-150',
            dropState === 'invalid'
              ? 'border-crit bg-crit-tint/75 text-crit'
              : dropState === 'valid'
                ? 'border-accent-signal bg-accent-tint text-fg'
                : 'border-accent-signal/35 bg-accent-tint/35 text-fg-secondary',
          )}
        >
          <span className="type-mono-sm leading-snug">{dropLabel}</span>
        </div>
      ) : (
        <div className="flex w-full flex-col items-center justify-center gap-1.5">
          {/* Status / Transit / RTT Pill */}
          {edgeView.label ? (
            <span
              translate="no"
              data-testid={`canvas-edge-pill-${edgeView.edgeIndex}`}
              data-probe-state={stateToDataAttr(edgeView.state)}
              className={cn(
                'waygate-pill mono inline-flex h-[22px] max-w-full items-center rounded-full border px-2 text-[0.6875rem] leading-none font-medium whitespace-nowrap',
                edgeView.pillClass,
              )}
              title={edgeView.label}
            >
              <span className={cn('truncate', getPillLabelClass(edgeView.label))}>{edgeView.label}</span>
            </span>
          ) : (
            <span aria-hidden="true" className="h-[22px]" />
          )}

          {/* SVG Horizontal Connector with optional pulse or crimson break badge */}
          <div className="relative flex w-full items-center justify-center">
            <svg
              aria-hidden="true"
              width={CANVAS_EDGE_WIDTH - 8}
              height={24}
              viewBox="0 0 128 24"
              className="w-full shrink-0 overflow-visible"
            >
              <line
                x1="2"
                y1="12"
                x2="116"
                y2="12"
                stroke={edgeView.strokeColor}
                strokeWidth={edgeView.isBreakPoint ? 2.25 : 1.75}
                strokeLinecap="round"
                strokeDasharray={edgeView.dashed ? '6 4' : undefined}
              />
              {edgeView.state === 'probing' && !reducedMotion ? (
                <line
                  x1="2"
                  y1="12"
                  x2="116"
                  y2="12"
                  stroke="var(--color-series-teal)"
                  strokeWidth={2.5}
                  strokeLinecap="round"
                  strokeDasharray="6 14"
                  className="animate-transit-pulse"
                />
              ) : null}
              <polygon points="113,7 126,12 113,17" fill={edgeView.strokeColor} />
            </svg>

            {edgeView.isBreakPoint ? (
              <span
                data-testid={`canvas-edge-break-${edgeView.edgeIndex}`}
                aria-label={t('chains.edgeBreakLabel')}
                className="absolute top-1/2 left-1/2 grid size-6 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full border border-crit bg-crit-tint text-crit"
              >
                <CloseIcon size={12} />
              </span>
            ) : null}
          </div>

          {/* Concise error callout right below the broken link */}
          {edgeView.isBreakPoint && edgeView.errorText ? (
            <div
              role="alert"
              data-testid={`canvas-edge-error-${edgeView.edgeIndex}`}
              title={edgeView.errorText}
              className="type-mono-sm line-clamp-2 w-full rounded-sm border border-crit/45 bg-crit-tint px-1.5 py-1 text-center text-[0.6875rem] leading-tight text-crit"
            >
              {edgeView.errorText}
            </div>
          ) : (
            <span aria-hidden="true" className="h-[22px]" />
          )}
        </div>
      )}
    </div>
  );
}

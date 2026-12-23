import { useRef } from 'react';
import type { ReactNode } from 'react';
import { useDroppable } from '@dnd-kit/core';
import { cn } from '@/common/cn';
import { PillLabel } from '@/common/ui';
import { useI18n } from '@/i18n';
import { CanvasScaleContext } from '../hooks/useCanvasScale';
import { useCanvasZoom } from '../hooks/useCanvasZoom';
import { CANVAS_DROPZONE_ID, type ChainDropTargetData } from '../model/dragHelpers';

export interface ZoomableCanvasViewportProps {
  naturalWidth: number;
  minAutoFitScale?: number;
  defaultContainerWidth?: number;
  enableCanvasDropzone?: boolean;
  onScaleChange?: (scale: number) => void;
  children: ReactNode;
  className?: string;
}

const DOT_GRID_STYLE = {
  backgroundImage: 'radial-gradient(circle, var(--color-line-hairline) 1px, transparent 1px)',
  backgroundSize: '20px 20px',
} as const;

export function ZoomableCanvasViewport({
  naturalWidth,
  minAutoFitScale,
  defaultContainerWidth,
  enableCanvasDropzone = false,
  onScaleChange,
  children,
  className,
}: ZoomableCanvasViewportProps) {
  const { t } = useI18n();
  const viewportRef = useRef<HTMLDivElement | null>(null);
  const contentRef = useRef<HTMLDivElement | null>(null);

  const zoom = useCanvasZoom({
    viewportRef,
    contentRef,
    naturalWidth,
    minAutoFitScale,
    defaultContainerWidth,
    onScaleChange,
  });

  const { setNodeRef: setDropzoneRef, isOver: isCanvasOver } = useDroppable({
    id: CANVAS_DROPZONE_ID,
    disabled: !enableCanvasDropzone,
    data: { type: 'canvas' } satisfies ChainDropTargetData,
  });

  const scaledWidth = Math.ceil(naturalWidth * zoom.scale);
  const scaledHeight = Math.ceil(zoom.contentHeight * zoom.scale);

  return (
    <div
      ref={setDropzoneRef}
      data-testid="zoomable-canvas-viewport"
      data-canvas-drop-over={enableCanvasDropzone && isCanvasOver ? 'true' : 'false'}
      style={DOT_GRID_STYLE}
      className={cn(
        'relative flex flex-col rounded-lg border bg-input transition-colors duration-150',
        enableCanvasDropzone && isCanvasOver ? 'border-accent-signal/60' : 'border-line-hairline',
        className,
      )}
    >
      {/* Dedicated zoom toolbar row outside the canvas nodes */}
      <div className="flex items-center justify-end border-b border-line-divider bg-elevated/45 px-3 py-2">
        <div
          role="toolbar"
          aria-label={t('chains.zoomToolbarAria')}
          className="inline-flex items-center gap-1 rounded-full border border-line-rim bg-elevated/95 p-1 shadow-none"
        >
          <button
            type="button"
            aria-label={t('chains.zoomOutAria')}
            disabled={!zoom.canZoomOut}
            onClick={zoom.zoomOut}
            className="waygate-touch-target grid size-9 place-items-center rounded-full text-[0.875rem] font-semibold text-fg-secondary transition-colors duration-150 hover:bg-elevated-hover hover:text-fg disabled:cursor-not-allowed disabled:opacity-40 md:size-7"
          >
            −
          </button>

          <span
            translate="no"
            data-testid="canvas-zoom-readout"
            className="type-mono-sm min-w-[44px] px-1 text-center text-fg"
          >
            {zoom.zoomPercent}
          </span>

          <button
            type="button"
            aria-label={t('chains.zoomInAria')}
            disabled={!zoom.canZoomIn}
            onClick={zoom.zoomIn}
            className="waygate-touch-target grid size-9 place-items-center rounded-full text-[0.875rem] font-semibold text-fg-secondary transition-colors duration-150 hover:bg-elevated-hover hover:text-fg disabled:cursor-not-allowed disabled:opacity-40 md:size-7"
          >
            +
          </button>

          <span aria-hidden="true" className="mx-0.5 h-4 w-px bg-line-divider" />

          <button
            type="button"
            aria-pressed={zoom.autoFit}
            title={t('chains.zoomAutoFitAria')}
            data-testid="canvas-zoom-fit-btn"
            onClick={zoom.resetAutoFit}
            className={cn(
              'waygate-touch-target waygate-pill inline-flex h-9 items-center gap-1 rounded-full border px-2.5 text-[0.75rem] leading-none font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150 md:h-7',
              zoom.autoFit
                ? 'waygate-pill-active border-accent-signal/40 text-fg'
                : 'border-transparent text-fg-secondary hover:bg-elevated-hover hover:text-fg',
            )}
          >
            {zoom.autoFit ? (
              <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" />
            ) : null}
            <PillLabel>{t('chains.zoomFit')}</PillLabel>
          </button>
        </div>
      </div>

      {/* Scroll-safe inner viewport with scaled bounding frame */}
      <div ref={viewportRef} className="w-full overflow-x-auto overflow-y-hidden px-3 py-5">
        <div
          data-testid="canvas-scaled-frame"
          className="relative mx-auto"
          style={{
            width: scaledWidth,
            height: scaledHeight,
          }}
        >
          <div
            ref={contentRef}
            data-testid="canvas-transform-layer"
            data-zoom-scale={zoom.scale.toFixed(2)}
            data-auto-fit={zoom.autoFit ? 'true' : 'false'}
            style={{
              width: naturalWidth,
              transform: `scale(${zoom.scale})`,
              transformOrigin: 'top left',
            }}
          >
            <CanvasScaleContext.Provider value={zoom.scale}>{children}</CanvasScaleContext.Provider>
          </div>
        </div>
      </div>
    </div>
  );
}

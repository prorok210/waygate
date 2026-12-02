import { useRef } from 'react';
import type { ReactNode } from 'react';
import { cn } from '@/common/cn';
import { useI18n } from '@/i18n';
import { useCanvasZoom } from '../hooks/useCanvasZoom';

export interface ZoomableCanvasViewportProps {
  naturalWidth: number;
  defaultContainerWidth?: number;
  children: ReactNode;
  className?: string;
}

const DOT_GRID_STYLE = {
  backgroundImage: 'radial-gradient(circle, var(--color-line-hairline) 1px, transparent 1px)',
  backgroundSize: '20px 20px',
} as const;

export function ZoomableCanvasViewport({
  naturalWidth,
  defaultContainerWidth,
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
    defaultContainerWidth,
  });

  const scaledWidth = Math.ceil(naturalWidth * zoom.scale);
  const scaledHeight = Math.ceil(zoom.contentHeight * zoom.scale);

  return (
    <div
      data-testid="zoomable-canvas-viewport"
      style={DOT_GRID_STYLE}
      className={cn('relative flex flex-col rounded-lg border border-line-hairline bg-input', className)}
    >
      {/* Top-right floating zoom toolbar */}
      <div
        role="toolbar"
        aria-label={t('chains.zoomToolbarAria')}
        className="absolute top-3 right-3 z-20 inline-flex items-center gap-1 rounded-full border border-line-rim bg-elevated/95 p-1 shadow-none backdrop-blur-xs"
      >
        <button
          type="button"
          aria-label={t('chains.zoomOutAria')}
          disabled={!zoom.canZoomOut}
          onClick={zoom.zoomOut}
          className="waygate-touch-target grid size-7 place-items-center rounded-full text-[0.875rem] font-semibold text-fg-secondary transition-colors duration-150 hover:bg-elevated-hover hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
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
          className="waygate-touch-target grid size-7 place-items-center rounded-full text-[0.875rem] font-semibold text-fg-secondary transition-colors duration-150 hover:bg-elevated-hover hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
        >
          +
        </button>

        <span aria-hidden="true" className="mx-0.5 h-4 w-px bg-line-divider" />

        <button
          type="button"
          aria-pressed={zoom.autoFit}
          aria-label={t('chains.zoomAutoFitAria')}
          data-testid="canvas-zoom-fit-btn"
          onClick={zoom.resetAutoFit}
          className={cn(
            'waygate-touch-target inline-flex h-7 items-center gap-1 rounded-full border px-2.5 text-[0.75rem] font-medium whitespace-nowrap transition-[background-color,color,border-color] duration-150',
            zoom.autoFit
              ? 'waygate-pill-active border-accent-signal/40 text-fg'
              : 'border-transparent text-fg-secondary hover:bg-elevated-hover hover:text-fg',
          )}
        >
          {zoom.autoFit ? <span aria-hidden="true" className="size-1.5 rounded-full bg-series-teal" /> : null}
          <span>
            {zoom.autoFit ? `${t('chains.zoomFit')} · ${t('chains.zoomAuto')}` : t('chains.zoomFit')}
          </span>
        </button>
      </div>

      {/* Scroll-safe inner viewport with scaled bounding frame */}
      <div ref={viewportRef} className="w-full overflow-x-auto overflow-y-hidden px-2 pt-14 pb-5">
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
            {children}
          </div>
        </div>
      </div>
    </div>
  );
}

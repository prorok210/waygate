import { useCallback, useEffect, useState } from 'react';
import type { RefObject } from 'react';
import {
  CANVAS_DEFAULT_HEIGHT,
  CANVAS_MAX_SCALE,
  CANVAS_MIN_SCALE,
  computeAutoFitScale,
  formatZoomPercent,
  stepZoomScale,
} from '../model/canvasLayout';

export interface UseCanvasZoomParams {
  viewportRef: RefObject<HTMLElement | null>;
  contentRef: RefObject<HTMLElement | null>;
  naturalWidth: number;
  minAutoFitScale?: number;
  defaultContainerWidth?: number;
  defaultContentHeight?: number;
  onScaleChange?: (scale: number) => void;
}

export interface UseCanvasZoomResult {
  scale: number;
  zoomPercent: string;
  autoFit: boolean;
  canZoomIn: boolean;
  canZoomOut: boolean;
  containerWidth: number;
  contentHeight: number;
  zoomIn: () => void;
  zoomOut: () => void;
  resetAutoFit: () => void;
}

export function useCanvasZoom({
  viewportRef,
  contentRef,
  naturalWidth,
  minAutoFitScale = CANVAS_MIN_SCALE,
  defaultContainerWidth = 1040,
  defaultContentHeight = CANVAS_DEFAULT_HEIGHT,
  onScaleChange,
}: UseCanvasZoomParams): UseCanvasZoomResult {
  const [containerWidth, setContainerWidth] = useState<number>(defaultContainerWidth);
  const [contentHeight, setContentHeight] = useState<number>(defaultContentHeight);
  const [autoFit, setAutoFit] = useState<boolean>(true);
  const [manualScale, setManualScale] = useState<number>(1);

  useEffect(() => {
    const viewportEl = viewportRef.current;
    if (!viewportEl) return undefined;

    const updateWidth = () => {
      const next = viewportEl.clientWidth;
      if (next > 0) {
        setContainerWidth(next);
      }
    };

    updateWidth();
    if (typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver((entries) => {
        for (const entry of entries) {
          if (entry.contentRect.width > 0) {
            setContainerWidth(entry.contentRect.width);
          }
        }
      });
      observer.observe(viewportEl);
      return () => observer.disconnect();
    }
    return undefined;
  }, [viewportRef]);

  useEffect(() => {
    const contentEl = contentRef.current;
    if (!contentEl) return undefined;

    const updateHeight = () => {
      const next = contentEl.offsetHeight || contentEl.scrollHeight;
      if (next > 0) {
        setContentHeight(next);
      }
    };

    updateHeight();
    if (typeof ResizeObserver === 'function') {
      const observer = new ResizeObserver((entries) => {
        for (const entry of entries) {
          if (entry.contentRect.height > 0) {
            setContentHeight(Math.ceil(entry.contentRect.height));
          }
        }
      });
      observer.observe(contentEl);
      return () => observer.disconnect();
    }
    return undefined;
  }, [contentRef, naturalWidth]);

  const autoScale = computeAutoFitScale(containerWidth, naturalWidth, minAutoFitScale);
  const scale = autoFit ? autoScale : manualScale;

  useEffect(() => {
    onScaleChange?.(scale);
  }, [onScaleChange, scale]);

  const zoomOut = useCallback(() => {
    setAutoFit(false);
    setManualScale(stepZoomScale(scale, 'out'));
  }, [scale]);

  const zoomIn = useCallback(() => {
    setAutoFit(false);
    setManualScale(stepZoomScale(scale, 'in'));
  }, [scale]);

  const resetAutoFit = useCallback(() => {
    setAutoFit(true);
  }, []);

  return {
    scale,
    zoomPercent: formatZoomPercent(scale),
    autoFit,
    canZoomIn: scale < CANVAS_MAX_SCALE - 0.001,
    canZoomOut: scale > CANVAS_MIN_SCALE + 0.001,
    containerWidth,
    contentHeight,
    zoomIn,
    zoomOut,
    resetAutoFit,
  };
}
